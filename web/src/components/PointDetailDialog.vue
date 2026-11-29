<script setup>
import { computed, ref, watch } from 'vue'
import MetaEditor from './MetaEditor.vue'

// 点位详情：地址（结构化 + 原始）与元数据。
//
// 地址格式由协议自己声明（/api/v1/protocols）。有 schema 时给结构化表单，
// 但原始地址输入始终保留 —— 非标协议总有表单表达不了的情况。
const props = defineProps({
  visible: { type: Boolean, default: false },
  point: { type: Object, default: () => ({}) },
  schema: { type: Object, default: null },
  metaSchema: { type: Object, default: null },
  protocol: { type: String, default: '' },
})
const emit = defineEmits(['update:visible', 'save'])

const form = ref({})
const parts = ref([])

const separator = computed(() => props.schema?.separator || '!')
const fields = computed(() => props.schema?.fields || [])
const hasSchema = computed(() => fields.value.length > 0)

const preview = computed(() => form.value.address || '（未设置）')
const metaCount = computed(() => Object.keys(form.value.meta || {}).length)

function parseAddress(addr) {
  const segs = (addr || '').split(separator.value)
  parts.value = fields.value.map((_, i) => segs[i] ?? '')
}

function compose() {
  const segs = fields.value.map((_, i) => (parts.value[i] ?? '').toString().trim())
  // 去掉尾部空段：像 writeFunc 这种可选字段留空时不能补出多余的 "!"
  while (segs.length && segs[segs.length - 1] === '') segs.pop()
  form.value.address = segs.join(separator.value)
}

watch(
  () => props.visible,
  (v) => {
    if (!v) return
    form.value = JSON.parse(JSON.stringify(props.point || {}))
    if (!form.value.meta) form.value.meta = {}
    parseAddress(form.value.address)
  },
  { immediate: true },
)

function close() {
  emit('update:visible', false)
}

function save() {
  emit('save', JSON.parse(JSON.stringify(form.value)))
  close()
}
</script>

<template>
  <el-dialog
    :model-value="visible"
    :title="`点位 ${form.id || ''} · 地址与元数据`"
    width="640px"
    @update:model-value="emit('update:visible', $event)"
  >
    <el-form label-width="110px">
      <el-form-item label="当前地址">
        <span class="mono">{{ preview }}</span>
        <span v-if="protocol" class="hint" style="margin-left: 8px">协议 {{ protocol }}</span>
      </el-form-item>

      <el-form-item label="原始地址">
        <el-input
          v-model="form.address"
          placeholder="直接编辑；格式由驱动解释"
          @input="parseAddress(form.address)"
        />
        <div class="hint">
          任何格式都能填 —— 结构化表单只是帮手，非标协议可直接写原始值。
        </div>
      </el-form-item>

      <template v-if="hasSchema">
        <el-divider content-position="left">
          {{ schema.title }}（{{ schema.example }}）
        </el-divider>

        <el-form-item v-for="(f, i) in fields" :key="f.key" :label="f.label" :required="f.required">
          <el-select
            v-if="f.type === 'select'"
            v-model="parts[i]"
            style="width: 100%"
            @change="compose"
          >
            <el-option
              v-for="opt in f.options || []"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>

          <el-input
            v-else
            v-model="parts[i]"
            :placeholder="f.default || ''"
            @input="compose"
          />

          <div v-if="f.hint" class="hint">{{ f.hint }}</div>
        </el-form-item>
      </template>

      <el-divider content-position="left">
        元数据<span v-if="metaCount" class="hint"> （{{ metaCount }} 项）</span>
      </el-divider>

      <MetaEditor v-model="form.meta" :schema="metaSchema" />
    </el-form>

    <template #footer>
      <el-button @click="close">取消</el-button>
      <el-button type="primary" @click="save">确定</el-button>
    </template>
  </el-dialog>
</template>
