<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'

// 任务定义：描述"做什么、什么时候做"。
//
// 步骤有两种编辑方式：
//   低手模式  选动作 + 填表单，后端按模板生成 Lua
//   高手模式  直接写 Lua（动作选「自定义脚本」）
//
// 触发时调度器直接生成一次执行写进编排库，不经过北向下发通道。

const loading = ref(false)
const jobs = ref([])
const templates = ref([])
const models = ref([])
const dialogVisible = ref(false)
const saving = ref(false)
const editing = ref(null)
const showScript = ref(false)

const TRIGGERS = [
  { value: 'manual', label: '手动执行', hint: '只在点击「立即执行」时运行' },
  { value: 'interval', label: '定时（固定间隔）', hint: '每隔 N 秒执行一次' },
  { value: 'cron', label: '定时（cron）', hint: '如 0 3 * * * 表示每天 03:00' },
]

function templateOf(action) {
  return templates.value.find((t) => t.id === action) || null
}

function emptyStep() {
  return { des: 'local', action: 'write', args: {}, script: '', params: '' }
}

function defaultArgs(tpl) {
  const out = {}
  for (const f of (tpl && tpl.fields) || []) {
    out[f.key] = f.default || ''
  }
  return out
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
    steps: [emptyStep()],
  }
}

const form = reactive(emptyJob())
const title = computed(() => (editing.value ? `编辑任务 ${form.name}` : '新建任务'))

const modelOptions = computed(() =>
  models.value.map((m) => ({ value: m.id, label: `${m.id}${m.name ? ' · ' + m.name : ''}` })),
)

function pointOptions(step) {
  const m = models.value.find((x) => x.id === step.args.model)
  return ((m && m.points) || []).map((p) => ({
    value: p.id,
    label: `${p.id}${p.name ? ' · ' + p.name : ''}`,
  }))
}

// previewScript 本地拼一份预览；保存时以后端渲染为准
function previewScript(step) {
  const tpl = templateOf(step.action)
  if (!tpl || step.action === 'script') return step.script || ''

  let out = tpl.template
  for (const f of tpl.fields || []) {
    const raw = (step.args[f.key] ?? '').toString().trim() || f.default || ''
    let lit = raw
    if (f.type === 'text') {
      lit = raw.replace(/\\/g, '\\\\').replace(/"/g, '\\"')
    }
    out = out.split(`{${f.key}}`).join(lit)
  }
  return out
}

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
  form.steps[0].args = defaultArgs(templateOf('write'))
  editing.value = null
  showScript.value = false
  dialogVisible.value = true
}

function openEdit(row) {
  const steps = (row.steps || []).map((s) => {
    const action = s.action || 'script'
    return {
      des: s.des || 'local',
      action,
      args: s.args || defaultArgs(templateOf(action)),
      script: s.script || '',
      params: s.params || '',
    }
  })
  if (!steps.length) steps.push(emptyStep())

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

function onActionChange(step) {
  const tpl = templateOf(step.action)
  step.args = defaultArgs(tpl)
}

function onModelChange(step) {
  step.args.point = ''
}

function addStep() {
  const s = emptyStep()
  s.args = defaultArgs(templateOf('write'))
  form.steps.push(s)
}

function removeStep(i) {
  form.steps.splice(i, 1)
}

async function save() {
  if (!form.name.trim()) {
    ElMessage.warning('请填写任务名')
    return
  }
  for (let i = 0; i < form.steps.length; i++) {
    const s = form.steps[i]
    const tpl = templateOf(s.action)
    if (s.action === 'script') {
      if (!s.script.trim()) {
        ElMessage.warning(`第 ${i + 1} 步：请输入脚本`)
        return
      }
      continue
    }
    for (const f of (tpl && tpl.fields) || []) {
      const v = (s.args[f.key] ?? '').toString().trim()
      if (f.required && !v) {
        ElMessage.warning(`第 ${i + 1} 步：请填写「${f.label}」`)
        return
      }
    }
  }

  saving.value = true
  try {
    const payload = {
      name: form.name.trim(),
      steps: form.steps.map((s) => ({
        des: s.des,
        action: s.action,
        args: s.action === 'script' ? {} : s.args,
        script: s.action === 'script' ? s.script : '',
        params: s.params || '',
      })),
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

function stepLabel(s) {
  const tpl = templateOf(s.action)
  return tpl ? tpl.name : '自定义脚本'
}

function fmt(ts) {
  if (!ts) return '-'
  const d = new Date(ts * 1000)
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
        <span class="sub">选动作、填参数即可；触发时直接生成一次执行，不经过北向下发</span>
      </h2>
      <div>
        <el-button :loading="loading" @click="load">刷新</el-button>
        <el-button type="primary" @click="openCreate">新建任务</el-button>
      </div>
    </div>

    <el-table v-loading="loading" :data="jobs" border stripe empty-text="还没有任务定义">
      <el-table-column prop="name" label="任务名" min-width="150">
        <template #default="{ row }"><span class="mono">{{ row.name }}</span></template>
      </el-table-column>

      <el-table-column label="做了什么" min-width="240">
        <template #default="{ row }">
          <el-tag
            v-for="(s, i) in row.steps || []"
            :key="i"
            size="small"
            effect="plain"
            style="margin-right: 4px"
          >
            {{ stepLabel(s) }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column label="触发" min-width="150">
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

      <el-table-column label="操作" width="210" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="runNow(row)">立即执行</el-button>
          <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
          <el-button link type="danger" @click="remove(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="hint" style="margin-top: 12px">
      执行进度在「协同」页查看；执行标识为 <code class="mono">job-&lt;任务名&gt;-&lt;时间戳&gt;</code>
    </div>

    <el-dialog v-model="dialogVisible" :title="title" width="820px" top="6vh">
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

        <el-divider content-position="left">
          步骤
          <el-switch
            v-model="showScript"
            size="small"
            active-text="显示脚本"
            style="margin-left: 12px"
          />
        </el-divider>

        <div v-for="(s, i) in form.steps" :key="i" class="step-card">
          <div class="step-head">
            <span class="step-no">#{{ i + 1 }}</span>
            <el-select
              v-model="s.action"
              size="small"
              style="width: 210px"
              @change="onActionChange(s)"
            >
              <el-option
                v-for="t in templates"
                :key="t.id"
                :label="t.name"
                :value="t.id"
              >
                <span>{{ t.name }}</span>
                <span class="hint" style="margin-left: 8px">{{ t.description }}</span>
              </el-option>
            </el-select>

            <el-input
              v-model="s.des"
              size="small"
              style="width: 190px"
              placeholder="在哪执行：local / node:S1"
            />

            <el-button
              link
              type="danger"
              size="small"
              :disabled="form.steps.length === 1"
              @click="removeStep(i)"
            >
              删除
            </el-button>
          </div>

          <div v-if="s.action !== 'script'" class="step-fields">
            <div v-for="f in (templateOf(s.action) || {}).fields || []" :key="f.key" class="field-row">
              <label class="field-label" :class="{ req: f.required }">{{ f.label }}</label>

              <el-select
                v-if="f.key === 'model'"
                v-model="s.args.model"
                size="small"
                filterable
                allow-create
                placeholder="选择模型"
                style="width: 260px"
                @change="onModelChange(s)"
              >
                <el-option v-for="o in modelOptions" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>

              <el-select
                v-else-if="f.key === 'point'"
                v-model="s.args.point"
                size="small"
                filterable
                allow-create
                placeholder="选择点位"
                style="width: 260px"
              >
                <el-option v-for="o in pointOptions(s)" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>

              <el-input
                v-else
                v-model="s.args[f.key]"
                size="small"
                :placeholder="f.default || ''"
                style="width: 260px"
              />

              <span v-if="f.hint" class="hint">{{ f.hint }}</span>
            </div>
          </div>

          <div v-else class="step-fields">
            <el-input
              v-model="s.script"
              type="textarea"
              :rows="4"
              placeholder="直接写 Lua，按 resp.lua 契约返回，如 return resp.ok()"
            />
          </div>

          <div v-if="showScript && s.action !== 'script'" class="script-preview">
            <div class="hint">将生成：</div>
            <pre class="mono">{{ previewScript(s) }}</pre>
          </div>
        </div>

        <el-button size="small" @click="addStep">添加步骤</el-button>
      </el-form>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.step-card {
  border: 1px solid #ebeef5;
  border-radius: 4px;
  padding: 10px;
  margin-bottom: 10px;
  background: #fafbfc;
}

.step-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

.step-no {
  font-family: monospace;
  color: #909399;
  width: 26px;
}

.field-row {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 6px;
}

.field-label {
  width: 110px;
  text-align: right;
  font-size: 13px;
  color: #606266;
}

.field-label.req::before {
  content: '*';
  color: #f56c6c;
  margin-right: 2px;
}

.script-preview {
  margin-top: 8px;
}

.script-preview pre {
  background: #f5f7fa;
  border-radius: 4px;
  padding: 8px;
  margin: 4px 0 0;
  font-size: 12px;
  white-space: pre-wrap;
}
</style>
