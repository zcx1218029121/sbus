<script setup>
import { ref, watch } from 'vue'

// 元数据编辑器：后端 Model.Meta / Point.Meta 是 map[string]string，
// 内容对配置层是不透明的（由驱动与上报逻辑解释），所以这里只做键值编辑。
const props = defineProps({
  modelValue: { type: Object, default: () => ({}) },
})
const emit = defineEmits(['update:modelValue'])

const rows = ref([])
// 记录自己最后一次 emit 出去的对象，避免父组件回传时重建列表（会丢焦点）
let lastEmitted = null

watch(
  () => props.modelValue,
  (v) => {
    if (v === lastEmitted) return
    rows.value = Object.entries(v || {}).map(([k, val]) => ({
      key: k,
      value: val == null ? '' : String(val),
    }))
  },
  { immediate: true },
)

function sync() {
  const out = {}
  for (const r of rows.value) {
    const k = (r.key || '').trim()
    if (!k) continue
    out[k] = r.value ?? ''
  }
  lastEmitted = out
  emit('update:modelValue', out)
}

function add() {
  rows.value.push({ key: '', value: '' })
}

function remove(i) {
  rows.value.splice(i, 1)
  sync()
}
</script>

<template>
  <div class="meta-editor">
    <div v-for="(row, i) in rows" :key="i" class="meta-row">
      <el-input v-model="row.key" size="small" placeholder="键，如 type" @input="sync" />
      <el-input v-model="row.value" size="small" placeholder="值，如 battery" @input="sync" />
      <el-button link type="danger" size="small" @click="remove(i)">删除</el-button>
    </div>

    <el-button size="small" @click="add">添加元数据</el-button>

    <div v-if="!rows.length" class="hint" style="margin-top: 8px">
      暂无元数据。元数据会原样透传给驱动与上报逻辑，配置层不做解释。
    </div>
  </div>
</template>

<style scoped>
.meta-row {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 8px;
}

.meta-row .el-input {
  flex: 1;
}
</style>
