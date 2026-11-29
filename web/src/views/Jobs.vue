<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'
import StepList from '../components/StepList.vue'

// 任务定义：描述"做什么、什么时候做"。
//
// 步骤用 StepList 递归编辑：普通动作填表单，条件/循环可嵌套子步骤。
// 保存时由后端把"步骤树"编译成平铺的跳转脚本，引擎只需要顺序执行。

const loading = ref(false)
const jobs = ref([])
const templates = ref([])
const models = ref([])
const dialogVisible = ref(false)
const saving = ref(false)
const editing = ref(null)
const showScript = ref(false)

// 执行记录
const historyVisible = ref(false)
const historyJob = ref(null)
const historyRuns = ref([])
const historyLoading = ref(false)

const TRIGGERS = [
  { value: 'manual', label: '手动执行', hint: '只在点击「立即执行」时运行' },
  { value: 'interval', label: '定时（固定间隔）', hint: '每隔 N 秒执行一次' },
  { value: 'cron', label: '定时（cron）', hint: '如 0 3 * * * 表示每天 03:00' },
]

function templateOf(action) {
  return templates.value.find((t) => t.id === action) || null
}

function makeStep() {
  const init = {}
  for (const f of (templateOf('write') || {}).fields || []) init[f.key] = f.default || ''
  return { des: 'local', action: 'write', args: init, script: '', children: [], else: [], params: '' }
}

function emptyJob() {
  return {
    name: '',
    trigger: 'manual',
    intervalSec: 300,
    cron: '0 3 * * *',
    maxRetry: 2,
    params: '',
    enabled: true,
    steps: [makeStep()],
  }
}

const form = reactive(emptyJob())
const title = computed(() => (editing.value ? `编辑任务 ${form.name}` : '新建任务'))

async function load() {
  loading.value = true
  try {
    const [jr, tp, ms] = await Promise.all([api.listJobs(), api.listStepTemplates(), api.listModels()])
    jobs.value = (jr && jr.items) || []
    templates.value = (tp && tp.items) || []
    models.value = ms || []
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    loading.value = false
  }
}

function openCreate() {
  Object.assign(form, emptyJob())
  editing.value = null
  showScript.value = false
  dialogVisible.value = true
}

function openEdit(row) {
  const steps = (row.steps || []).map((s) => ({
    des: s.des || 'local',
    action: s.action || 'script',
    args: s.args || {},
    script: s.script || '',
    children: s.children || [],
    else: s.else || [],
    params: s.params || '',
  }))
  if (!steps.length) steps.push(makeStep())

  Object.assign(form, emptyJob(), {
    name: row.name,
    trigger: row.trigger,
    intervalSec: row.intervalSec,
    cron: row.cron,
    maxRetry: row.maxRetry,
    params: row.params,
    enabled: row.enabled,
    steps,
  })
  editing.value = row
  showScript.value = false
  dialogVisible.value = true
}

// validateSteps 递归校验步骤树。返回错误信息，空串表示通过。
function validateSteps(steps, path = '') {
  for (let i = 0; i < steps.length; i++) {
    const s = steps[i]
    const where = `${path}#${i + 1}`

    if (s.action === 'script') {
      if (!s.script || !s.script.trim()) return `${where}：请输入脚本`
      continue
    }

    const tpl = templateOf(s.action)
    if (!tpl) return `${where}：未选择动作`

    for (const f of tpl.fields || []) {
      const v = (s.args[f.key] ?? '').toString().trim()
      if (f.required && !v) return `${where}：请填写「${f.label}」`
    }

    if (tpl.nested === 'children' || tpl.nested === 'both') {
      if (!(s.children || []).length) return `${where}：「${tpl.name}」里至少要有一个步骤`
      const err = validateSteps(s.children, where + '.')
      if (err) return err
    }
    if (tpl.nested === 'both' && (s.else || []).length) {
      const err = validateSteps(s.else, where + '.否则')
      if (err) return err
    }
  }
  return ''
}

async function save() {
  if (!form.name.trim()) {
    ElMessage.warning('请填写任务名')
    return
  }
  const err = validateSteps(form.steps)
  if (err) {
    ElMessage.warning(err)
    return
  }

  saving.value = true
  try {
    const payload = {
      name: form.name.trim(),
      steps: JSON.parse(JSON.stringify(form.steps)),
      trigger: form.trigger,
      intervalSec: Number(form.intervalSec) || 0,
      cron: form.cron || '',
      maxRetry: Number(form.maxRetry) || 0,
      params: form.params || '',
      enabled: !!form.enabled,
    }
    if (editing.value) {
      await api.updateJob(editing.value.id, payload)
    } else {
      await api.createJob(payload)
    }
    dialogVisible.value = false
    ElMessage.success('已保存')
    await load()
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    saving.value = false
  }
}

async function openHistory(row) {
  historyJob.value = row
  historyRuns.value = []
  historyVisible.value = true
  await loadHistory()
}

async function loadHistory() {
  if (!historyJob.value) return
  historyLoading.value = true
  try {
    const r = await api.listBranches(50, historyJob.value.name)
    historyRuns.value = (r && r.items) || []
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    historyLoading.value = false
  }
}

function runState(row) {
  if (row.done && row.code === 0) return { label: '完成', type: 'success' }
  if (row.code === 1) return { label: '异常结束', type: 'danger' }
  if (row.done) return { label: '已结束', type: 'info' }
  return { label: '执行中', type: 'warning' }
}

async function runNow(row) {
  try {
    const r = await api.runJob(row.id)
    ElMessage.success(`已生成执行 ${r.seq}`)
    await load()
  } catch (e) {
    ElMessage.error(e.message)
  }
}

async function remove(row) {
  try {
    await ElMessageBox.confirm(`确定删除任务「${row.name}」？已产生的执行记录会保留。`, '删除确认', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  try {
    await api.deleteJob(row.id)
    ElMessage.success('已删除')
    await load()
  } catch (e) {
    ElMessage.error(e.message)
  }
}

function triggerLabel(row) {
  if (row.trigger === 'interval') return `每 ${row.intervalSec} 秒`
  if (row.trigger === 'cron') return `cron: ${row.cron}`
  return '手动'
}

// 列表里展示"做了什么"，按动作名（递归展开嵌套）
function actionNames(steps, out = []) {
  for (const s of steps || []) {
    const tpl = templateOf(s.action)
    out.push(tpl ? tpl.name : '自定义脚本')
    if (s.children && s.children.length) actionNames(s.children, out)
    if (s.else && s.else.length) actionNames(s.else, out)
  }
  return out
}

function summary(row) {
  const names = actionNames(row.steps)
  return names.slice(0, 4).join(' → ') + (names.length > 4 ? ` 等 ${names.length} 步` : '')
}

// fmt 兼容两种时间：任务排期是 Unix 秒，执行记录是 RFC3339 字符串
function fmt(ts) {
  if (!ts) return '-'
  const d = typeof ts === 'number' ? new Date(ts * 1000) : new Date(ts)
  if (isNaN(d.getTime())) return '-'
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getMonth() + 1}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

onMounted(load)
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h2>
        任务
        <span class="sub">选动作填参数即可；支持条件判断与循环，触发时直接生成一次执行</span>
      </h2>
      <div>
        <el-button :loading="loading" @click="load">刷新</el-button>
        <el-button type="primary" @click="openCreate">新建任务</el-button>
      </div>
    </div>

    <el-table v-loading="loading" :data="jobs" border stripe empty-text="还没有任务定义">
      <el-table-column prop="name" label="任务名" min-width="140">
        <template #default="{ row }"><span class="mono">{{ row.name }}</span></template>
      </el-table-column>

      <el-table-column label="做了什么" min-width="280">
        <template #default="{ row }">
          <span class="hint">{{ summary(row) }}</span>
        </template>
      </el-table-column>

      <el-table-column label="触发" min-width="140">
        <template #default="{ row }">{{ triggerLabel(row) }}</template>
      </el-table-column>

      <el-table-column label="下次执行" width="140">
        <template #default="{ row }">{{ fmt(row.nextRunAt) }}</template>
      </el-table-column>

      <el-table-column label="上次执行" width="140">
        <template #default="{ row }">{{ fmt(row.lastRunAt) }}</template>
      </el-table-column>

      <el-table-column label="启用" width="70" align="center">
        <template #default="{ row }">
          <el-tag :type="row.enabled ? 'success' : 'info'" size="small" effect="plain">
            {{ row.enabled ? '是' : '否' }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column label="操作" width="280" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="runNow(row)">立即执行</el-button>
          <el-button link type="primary" @click="openHistory(row)">执行记录</el-button>
          <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
          <el-button link type="danger" @click="remove(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="hint" style="margin-top: 12px">
      执行进度在「协同」页查看；执行标识为 <code class="mono">job-&lt;任务名&gt;-&lt;时间戳&gt;</code>
    </div>

    <el-dialog
      v-model="historyVisible"
      :title="historyJob ? `执行记录 · ${historyJob.name}` : '执行记录'"
      width="820px"
      top="8vh"
    >
      <div style="margin-bottom: 10px; display: flex; align-items: center; gap: 12px">
        <span class="hint">最近 {{ historyRuns.length }} 次</span>
        <el-button size="small" :loading="historyLoading" @click="loadHistory">刷新</el-button>
      </div>

      <el-table :data="historyRuns" size="small" empty-text="还没有执行记录" max-height="460">
        <el-table-column type="expand">
          <template #default="{ row }">
            <div style="padding: 6px 20px">
              <el-table :data="row.steps" size="small" border>
                <el-table-column prop="index" label="#" width="46" />
                <el-table-column label="目标" width="130">
                  <template #default="{ row: st }">
                    <span class="mono">{{ st.des || 'local' }}</span>
                  </template>
                </el-table-column>
                <el-table-column label="状态" width="76">
                  <template #default="{ row: st }">
                    <el-tag :type="st.status === 0 ? 'success' : 'danger'" size="small" effect="plain">
                      {{ st.status === 0 ? '正常' : '异常' }}
                    </el-tag>
                  </template>
                </el-table-column>
                <el-table-column label="结果" min-width="300">
                  <template #default="{ row: st }">
                    <span class="mono" style="word-break: break-all">{{ st.result || '-' }}</span>
                  </template>
                </el-table-column>
              </el-table>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="执行标识" min-width="260">
          <template #default="{ row }"><span class="mono">{{ row.seq }}</span></template>
        </el-table-column>

        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="runState(row).type" size="small" effect="plain">{{ runState(row).label }}</el-tag>
          </template>
        </el-table-column>

        <el-table-column label="进度" width="80">
          <template #default="{ row }">{{ row.done ? row.total : row.stage }} / {{ row.total }}</template>
        </el-table-column>

        <el-table-column label="时间" width="130">
          <template #default="{ row }">{{ fmt(row.updatedAt) }}</template>
        </el-table-column>
      </el-table>
    </el-dialog>

    <el-dialog v-model="dialogVisible" :title="title" width="860px" top="5vh">
      <el-form :model="form" label-width="110px">
        <el-row :gutter="12">
          <el-col :span="10">
            <el-form-item label="任务名" required>
              <el-input v-model="form.name" :disabled="!!editing" placeholder="如 每日巡检" />
            </el-form-item>
          </el-col>
          <el-col :span="7">
            <el-form-item label="最大重试">
              <el-input-number v-model="form.maxRetry" :min="0" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="7">
            <el-form-item label="启用">
              <el-switch v-model="form.enabled" />
            </el-form-item>
          </el-col>
        </el-row>

        <el-form-item label="触发方式" required>
          <el-radio-group v-model="form.trigger">
            <el-radio-button v-for="t in TRIGGERS" :key="t.value" :value="t.value">
              {{ t.label }}
            </el-radio-button>
          </el-radio-group>
          <div class="hint">{{ (TRIGGERS.find((t) => t.value === form.trigger) || {}).hint }}</div>
        </el-form-item>

        <el-form-item v-if="form.trigger === 'interval'" label="间隔（秒）">
          <el-input-number v-model="form.intervalSec" :min="5" :step="60" controls-position="right" />
          <span class="hint" style="margin-left: 12px">最小 5 秒</span>
        </el-form-item>

        <el-form-item v-if="form.trigger === 'cron'" label="cron 表达式">
          <el-input v-model="form.cron" placeholder="分 时 日 月 周，如 0 3 * * *" />
          <div class="hint">
            5 段：分(0-59) 时(0-23) 日(1-31) 月(1-12) 周(0-6，0=周日)。
            支持 <code class="mono">*/5</code>、<code class="mono">8-18/2</code>、<code class="mono">1,15</code>。
          </div>
        </el-form-item>

        <el-form-item label="任务入参">
          <el-input v-model="form.params" placeholder='JSON 字符串，可留空，如 {"cabinet":"1"}' />
        </el-form-item>

        <el-divider content-position="left">
          步骤
          <el-switch
            v-model="showScript"
            size="small"
            active-text="显示脚本"
            style="margin-left: 12px"
          />
        </el-divider>

        <StepList
          :steps="form.steps"
          :templates="templates"
          :models="models"
          :show-script="showScript"
          :depth="0"
        />
      </el-form>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>
