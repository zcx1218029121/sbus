<script setup>
import { computed, reactive, ref, watch } from 'vue'

// 元数据编辑器。
//
// Meta 是 map[string]string，但键有明确语义（上报分组、驱动解析都在读固定键名），
// 所以按后端给的 schema 渲染已知键：带标签、取值建议与说明。
//
// 未在 schema 里的键仍然允许存在（驱动/平台可能有自定义键），
// 归入"未识别字段"，并给出疑似拼写提示 —— "sLen" 与 " type" 这类
// 静默失效的拼写错误就是靠这一步暴露的。
const props = defineProps({
  modelValue: { type: Object, default: () => ({}) },
  schema: { type: Object, default: null },
})

const emit = defineEmits(['update:modelValue'])

const known = computed(() => (props.schema && props.schema.fields) || [])
const knownKeys = computed(() => new Set(known.value.map((f) => f.key)))

// 已知键的取值
const values = reactive({})
// 未识别的键
const extras = ref([])

let lastEmitted = null

function split(obj) {
  const src = obj || {}
  const v = {}
  const e = []
  for (const [k, val] of Object.entries(src)) {
    if (knownKeys.value.has(k)) {
      v[k] = val == null ? '' : String(val)
    } else {
      e.push({ key: k, value: val == null ? '' : String(val) })
    }
  }
  // 没有出现的已知键留空
  for (const f of known.value) {
    if (!(f.key in v)) v[f.key] = ''
  }
  return { v, e }
}

watch(
  () => props.modelValue,
  (v) => {
    if (v === lastEmitted) return
    const { v: kv, e } = split(v)
    for (const k of Object.keys(values)) delete values[k]
    Object.assign(values, kv)
    extras.value = e
  },
  { immediate: true, deep: false },
)

// schema 变化时重新切分（例如从模型元数据切到点位元数据）
watch(
  () => props.schema,
  () => {
    const { v: kv, e } = split(props.modelValue)
    for (const k of Object.keys(values)) delete values[k]
    Object.assign(values, kv)
    extras.value = e
  },
)

function sync() {
  const out = {}
  for (const f of known.value) {
    const val = values[f.key]
    if (val !== undefined && val !== null && String(val).trim() !== '') {
      out[f.key] = String(val)
    }
  }
  for (const e of extras.value) {
    const k = (e.key || '').trim()
    if (!k) continue
    out[k] = e.value ?? ''
  }
  lastEmitted = out
  emit('update:modelValue', out)
}

function addExtra() {
  extras.value.push({ key: '', value: '' })
}

function removeExtra(i) {
  extras.value.splice(i, 1)
  sync()
}

// 未识别键的拼写提示：去掉首尾空白并忽略大小写后能对上已知键，就是拼错了
function suggestion(key) {
  const norm = (key || '').trim().toLowerCase()
  if (!norm) return ''
  const hit = known.value.find((f) => f.key.toLowerCase() === norm)
  if (hit && hit.key !== key) return `疑似拼写错误，应为「${hit.key}」`
  return ''
}
</script>

<template>
  <div class="meta-editor">
    <el-form v-if="known.length" label-width="150px" label-position="left">
      <el-form-item v-for="f in known" :key="f.key" :label="f.label">
        <el-select
          v-if="f.type === 'select'"
          v-model="values[f.key]"
          filterable
          allow-create
          clearable
          placeholder="未设置"
          style="width: 100%"
          @change="sync"
        >
          <el-option v-for="o in f.options || []" :key="o" :label="o" :value="o" />
        </el-select>

        <el-input
          v-else
          v-model="values[f.key]"
          :placeholder="f.type === 'int' ? '数字' : ''"
          clearable
          @input="sync"
        />

        <div v-if="f.hint" class="hint">
          <code class="mono">{{ f.key }}</code> — {{ f.hint }}
        </div>
      </el-form-item>
    </el-form>

    <el-divider v-if="known.length" content-position="left">未识别字段</el-divider>

    <el-alert
      v-if="known.length && extras.length"
      type="warning"
      :closable="false"
      show-icon
      :title="`${extras.length} 个键不在已知语义内，会原样透传`"
      style="margin-bottom: 10px"
    />

    <div v-for="(row, i) in extras" :key="i" class="extra-row">
      <el-input v-model="row.key" size="small" placeholder="键" style="width: 160px" @input="sync" />
      <el-input v-model="row.value" size="small" placeholder="值" style="flex: 1" @input="sync" />
      <el-button link type="danger" size="small" @click="removeExtra(i)">删除</el-button>
      <div v-if="known.length && suggestion(row.key)" class="hint" style="width: 100%">
        ⚠ {{ suggestion(row.key) }}
      </div>
    </div>

    <el-button size="small" @click="addExtra">添加字段</el-button>

    <div v-if="!known.length" class="hint" style="margin-top: 8px">
      该协议未声明会用到的元数据键，这里的键原样透传，不参与任何逻辑。
    </div>
    <div v-else-if="!extras.length" class="hint" style="margin-top: 8px">
      上面 {{ known.length }} 个键是本协议会用到的；其余键可以在这里补充，同样原样透传。
    </div>
  </div>
</template>

<style scoped>
.extra-row {
  display: flex;
  gap: 8px;
  align-items: center;
  flex-wrap: wrap;
  margin-bottom: 8px;
}

.hint code {
  background: #f5f7fa;
  padding: 0 4px;
  border-radius: 3px;
}
</style>
