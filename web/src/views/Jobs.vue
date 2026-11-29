<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'

// 任务定义：描述"做什么、什么时候做"。
//
// 与北向下发解耦：定时或手动触发时，调度器直接把一次执行写进编排库，
// 由编排引擎推进，不需要北向命令参与。

const loading = ref(false)
const jobs = ref([])
const dialogVisible = ref(false)
const saving = ref(false)
const editing = ref(null)

const TRIGGERS = [
  { value: 'manual', label: '手动执行', hint: '只在点击「立即执行」时运行' },
  { value: 'interval', label: '定时（固定间隔）', hint: '每隔 N 秒执行一次' },
  { value: 'cron', label: '定时（cron）', hint: '如 0 3 * * * 表示每天 03:00' },
]

function emptyJob() {
  return {
    name: '',
    trigger: 'manual',
    intervalSec: 300,
    cron: '0 3 * * *',
    maxRetry: 2,
    params: '',
    enabled: true,
    steps: [{ des: 'local', script: 'return resp.ok()', params: '' }],
  }
}

const form = reactive(emptyJob())
const title = computed(() => (editing.value ? `编辑任务 ${form.name}` : '新建任务'))

async function load() {
  loading.value = true
  try {
    const r = (await api.listJobs()) || {}
    jobs.value = r.items || []
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    loading.value = false
  }
}

function openCreate() {
  Object.assign(form, emptyJob())
  editing.value = null
  dialogVisible.value = true
}

function openEdit(row) {
  Object.assign(form, emptyJob(), {
    ...row,
    steps: (row.steps || []).map((s) => ({ des: s.des || '', script: s.script || '', params: s.params || '' })),
  })
  if (!form.steps.length) form.steps.push({ des: 'local', script: 'return resp.ok()', params: '' })
  editing.value = row
  dialogVisible.value = true
}

async function save() {
  if (!form.name.trim()) {
    ElMessage.warning('请填写任务名')
    return
  }
  if (!form.steps.length || form.steps.some((s) => !s.script.trim())) {
    ElMessage.warning('每个步骤都要有脚本')
    return
  }

  saving.value = true
  try {
    const payload = {
      name: form.name.trim(),
      steps: form.steps,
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

function addStep() {
  form.steps.push({ des: 'local', script: '', params: '' })
}

function removeStep(i) {
  form.steps.splice(i, 1)
}

function triggerLabel(row) {
  if (row.trigger === 'interval') return `每 ${row.intervalSec} 秒`
  if (row.trigger === 'cron') return `cron: ${row.cron}`
  return '手动'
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
        <span class="sub">定义"做什么、什么时候做"；触发时直接生成一次执行，不经过北向下发</span>
      </h2>
      <div>
        <el-button :loading="loading" @click="load">刷新</el-button>
        <el-button type="primary" @click="openCreate">新建任务</el-button>
      </div>
    </div>

    <el-table v-loading="loading" :data="jobs" border stripe empty-text="还没有任务定义">
      <el-table-column prop="name" label="任务名" min-width="160">
        <template #default="{ row }"><span class="mono">{{ row.name }}</span></template>
      </el-table-column>

      <el-table-column label="触发" min-width="170">
        <template #default="{ row }">{{ triggerLabel(row) }}</template>
      </el-table-column>

      <el-table-column label="步骤" width="80" align="center">
        <template #default="{ row }">{{ (row.steps || []).length }}</template>
      </el-table-column>

      <el-table-column label="下次执行" width="150">
        <template #default="{ row }">{{ fmt(row.nextRunAt) }}</template>
      </el-table-column>

      <el-table-column label="上次执行" width="150">
        <template #default="{ row }">{{ fmt(row.lastRunAt) }}</template>
      </el-table-column>

      <el-table-column label="启用" width="80" align="center">
        <template #default="{ row }">
          <el-tag :type="row.enabled ? 'success' : 'info'" size="small" effect="plain">
            {{ row.enabled ? '启用' : '停用' }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column label="操作" width="220" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="runNow(row)">立即执行</el-button>
          <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
          <el-button link type="danger" @click="remove(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="hint" style="margin-top: 12px">
      执行的进度与结果在「协同」页查看。任务名会作为执行 Seq 的前缀：<code class="mono">job-&lt;任务名&gt;-&lt;时间戳&gt;</code>
    </div>

    <el-dialog v-model="dialogVisible" :title="title" width="760px">
      <el-form :model="form" label-width="120px">
        <el-form-item label="任务名" required>
          <el-input v-model="form.name" :disabled="!!editing" placeholder="如 每日巡检" />
        </el-form-item>

        <el-form-item label="触发方式" required>
          <el-radio-group v-model="form.trigger">
            <el-radio-button v-for="t in TRIGGERS" :key="t.value" :value="t.value">
              {{ t.label }}
            </el-radio-button>
          </el-radio-group>
          <div class="hint">
            {{ (TRIGGERS.find((t) => t.value === form.trigger) || {}).hint }}
          </div>
        </el-form-item>

        <el-form-item v-if="form.trigger === 'interval'" label="间隔（秒）">
          <el-input-number v-model="form.intervalSec" :min="5" :step="60" controls-position="right" />
          <span class="hint" style="margin-left: 12px">最小 5 秒</span>
        </el-form-item>

        <el-form-item v-if="form.trigger === 'cron'" label="cron 表达式">
          <el-input v-model="form.cron" placeholder="分 时 日 月 周，如 0 3 * * *" />
          <div class="hint">
            5 段：分钟(0-59) 小时(0-23) 日(1-31) 月(1-12) 周(0-6，0=周日)。
            支持 <code class="mono">*/5</code>、<code class="mono">8-18/2</code>、<code class="mono">1,15</code>。
          </div>
        </el-form-item>

        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="最大重试">
              <el-input-number v-model="form.maxRetry" :min="0" controls-position="right" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="启用调度">
              <el-switch v-model="form.enabled" />
            </el-form-item>
          </el-col>
        </el-row>

        <el-form-item label="任务入参">
          <el-input v-model="form.params" placeholder='JSON 字符串，可留空，如 {"cabinet":"1"}' />
        </el-form-item>

        <el-form-item label="步骤">
          <div style="width: 100%">
            <div v-for="(s, i) in form.steps" :key="i" class="step-row">
              <div class="step-head">
                <span class="mono">#{{ i }}</span>
                <el-input
                  v-model="s.des"
                  size="small"
                  placeholder="目标：local / node:S1 / model:smoke"
                  style="width: 260px"
                />
                <el-button link type="danger" size="small" :disabled="form.steps.length === 1" @click="removeStep(i)">
                  删除
                </el-button>
              </div>
              <el-input
                v-model="s.script"
                type="textarea"
                :rows="3"
                placeholder="Lua 脚本，按 resp.lua 契约返回，如 return resp.ok()"
              />
            </div>
            <el-button size="small" @click="addStep">添加步骤</el-button>
          </div>
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.step-row {
  border: 1px solid #ebeef5;
  border-radius: 4px;
  padding: 8px;
  margin-bottom: 8px;
}

.step-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}
</style>
