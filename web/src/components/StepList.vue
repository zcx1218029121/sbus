<script setup>
// StepList 递归渲染步骤列表。
//
// 条件判断与循环会嵌套子步骤，所以这里自己复用自己。
// 直接修改传入数组的元素（不是在替换 props），保持与父组件的同一份数据。
const props = defineProps({
  steps: { type: Array, required: true },
  templates: { type: Array, default: () => [] },
  models: { type: Array, default: () => [] },
  showScript: { type: Boolean, default: false },
  depth: { type: Number, default: 0 },
})

function templateOf(action) {
  return props.templates.find((t) => t.id === action) || null
}

function defaultArgs(tpl) {
  const out = {}
  for (const f of (tpl && tpl.fields) || []) {
    out[f.key] = f.default || ''
  }
  return out
}

function makeStep() {
  return { des: 'local', action: 'write', args: defaultArgs(templateOf('write')), script: '', children: [], else: [], params: '' }
}

function onActionChange(step) {
  const tpl = templateOf(step.action)
  step.args = defaultArgs(tpl)
  if (tpl && (tpl.nested === 'children' || tpl.nested === 'both')) {
    if (!Array.isArray(step.children)) step.children = []
    if (tpl.nested === 'both' && !Array.isArray(step.else)) step.else = []
  }
}

function onModelChange(step) {
  step.args.point = ''
  syncRoute(step)
}

function addTo(list) {
  list.push(makeStep())
}

function removeFrom(list, i) {
  list.splice(i, 1)
}

function modelOptions() {
  return props.models.map((m) => ({
    value: m.id,
    // 从机模型标注归属节点，避免选错地方
    label: `${m.id}${m.name ? ' · ' + m.name : ''}${m.local === false && m.node ? `（${m.node}）` : ''}`,
  }))
}

function modelOf(id) {
  return props.models.find((x) => x.id === id)
}

// 写入从机点位必须把这一步路由到归属节点，否则本机没有对应设备，必然失败
function syncRoute(s) {
  const m = modelOf(s.args.model)
  if (!m || m.local !== false) return
  if (s.action !== 'write') return
  const want = `model:${m.id}`
  if (!s.des || s.des === 'local') s.des = want
}

function pointOptions(step) {
  const m = props.models.find((x) => x.id === step.args.model)
  return ((m && m.points) || []).map((p) => ({
    value: p.id,
    label: `${p.id}${p.name ? ' · ' + p.name : ''}`,
  }))
}

function previewScript(step) {
  const tpl = templateOf(step.action)
  if (!tpl || step.action === 'script' || !tpl.template) return step.script || ''

  let out = tpl.template
  for (const f of tpl.fields || []) {
    const raw = (step.args[f.key] ?? '').toString().trim() || f.default || ''
    let lit = raw
    if (f.type === 'text' || f.type === 'select') {
      lit = raw.replace(/\\/g, '\\\\').replace(/"/g, '\\"')
    }
    out = out.split(`{${f.key}}`).join(lit)
  }
  return out
}

defineExpose({ makeStep })
</script>

<template>
  <div class="step-list" :class="{ nested: depth > 0 }">
    <div v-for="(s, i) in steps" :key="i" class="step-card">
      <div class="step-head">
        <span class="step-no">#{{ i + 1 }}</span>

        <el-select v-model="s.action" size="small" style="width: 200px" @change="onActionChange(s)">
          <el-option v-for="t in templates" :key="t.id" :label="t.name" :value="t.id">
            <span>{{ t.name }}</span>
            <span class="hint" style="margin-left: 8px">{{ t.description }}</span>
          </el-option>
        </el-select>

        <el-input
          v-model="s.des"
          size="small"
          style="width: 180px"
          placeholder="在哪执行：local / node:S1"
        />

        <el-button link type="danger" size="small" @click="removeFrom(steps, i)">删除</el-button>
      </div>

      <!-- 普通动作：表单 -->
      <div v-if="s.action !== 'script' && s.action !== 'if' && s.action !== 'loop'" class="fields">
        <div v-for="f in (templateOf(s.action) || {}).fields || []" :key="f.key" class="field-row">
          <label class="field-label" :class="{ req: f.required }">{{ f.label }}</label>

          <el-select
            v-if="f.key === 'model'"
            v-model="s.args.model"
            size="small"
            filterable
            allow-create
            placeholder="选择模型"
            style="width: 250px"
            @change="onModelChange(s)"
          >
            <el-option v-for="o in modelOptions()" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>

          <el-select
            v-else-if="f.key === 'point'"
            v-model="s.args.point"
            size="small"
            filterable
            allow-create
            placeholder="选择点位"
            style="width: 250px"
          >
            <el-option v-for="o in pointOptions(s)" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>

          <el-select v-else-if="f.type === 'select'" v-model="s.args[f.key]" size="small" style="width: 250px">
            <el-option v-for="o in f.options || []" :key="o" :label="o" :value="o" />
          </el-select>

          <el-input
            v-else
            v-model="s.args[f.key]"
            size="small"
            :placeholder="f.default || ''"
            style="width: 250px"
          />

          <span v-if="f.hint" class="hint">{{ f.hint }}</span>
        </div>
      </div>

      <!-- 自定义脚本 -->
      <div v-else-if="s.action === 'script'" class="fields">
        <el-input
          v-model="s.script"
          type="textarea"
          :rows="4"
          placeholder="直接写 Lua，按 resp.lua 契约返回，如 return resp.ok()"
        />
      </div>

      <!-- 条件判断：参数 + 两个分支 -->
      <template v-else-if="s.action === 'if'">
        <div class="fields">
          <div v-for="f in (templateOf('if') || {}).fields || []" :key="f.key" class="field-row">
            <label class="field-label" :class="{ req: f.required }">{{ f.label }}</label>
            <el-select v-if="f.type === 'select'" v-model="s.args[f.key]" size="small" style="width: 160px">
              <el-option v-for="o in f.options || []" :key="o" :label="o" :value="o" />
            </el-select>
            <el-input v-else v-model="s.args[f.key]" size="small" style="width: 250px" :placeholder="f.default || ''" />
            <span v-if="f.hint" class="hint">{{ f.hint }}</span>
          </div>
        </div>

        <div class="branch">
          <div class="branch-title">则（成立时执行）</div>
          <StepList
            :steps="s.children"
            :templates="templates"
            :models="models"
            :show-script="showScript"
            :depth="depth + 1"
          />
          <el-button size="small" @click="addTo(s.children)">添加步骤</el-button>
        </div>

        <div class="branch">
          <div class="branch-title">否则（不成立时执行，可留空）</div>
          <StepList
            :steps="s.else"
            :templates="templates"
            :models="models"
            :show-script="showScript"
            :depth="depth + 1"
          />
          <el-button size="small" @click="addTo(s.else)">添加步骤</el-button>
        </div>
      </template>

      <!-- 循环：次数 + 循环体 -->
      <template v-else-if="s.action === 'loop'">
        <div class="fields">
          <div v-for="f in (templateOf('loop') || {}).fields || []" :key="f.key" class="field-row">
            <label class="field-label" :class="{ req: f.required }">{{ f.label }}</label>
            <el-input v-model="s.args[f.key]" size="small" style="width: 120px" :placeholder="f.default || ''" />
            <span v-if="f.hint" class="hint">{{ f.hint }}</span>
          </div>
        </div>

        <div class="branch">
          <div class="branch-title">循环体</div>
          <StepList
            :steps="s.children"
            :templates="templates"
            :models="models"
            :show-script="showScript"
            :depth="depth + 1"
          />
          <el-button size="small" @click="addTo(s.children)">添加步骤</el-button>
        </div>
      </template>

      <div v-if="showScript && previewScript(s)" class="script-preview">
        <div class="hint">将生成：</div>
        <pre class="mono">{{ previewScript(s) }}</pre>
      </div>
    </div>

    <el-button v-if="depth === 0" size="small" @click="addTo(steps)">添加步骤</el-button>
  </div>
</template>

<style scoped>
.step-list.nested {
  margin-left: 12px;
  padding-left: 10px;
  border-left: 2px solid #e4e7ed;
}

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

.branch {
  margin: 8px 0 0 26px;
}

.branch-title {
  font-size: 12px;
  color: #909399;
  margin-bottom: 6px;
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
