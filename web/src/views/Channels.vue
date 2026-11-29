<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api, channelPayload, normalizeChannel } from '../api'

const loading = ref(false)
const channels = ref([])
const protocols = ref([])

const dialogVisible = ref(false)
const saving = ref(false)
const isNew = ref(false)
const issues = ref([])

const form = reactive(emptyChannel())

const PARITIES = [
  { value: 'N', label: 'N 无校验' },
  { value: 'E', label: 'E 偶校验' },
  { value: 'O', label: 'O 奇校验' },
  { value: 'M', label: 'M Mark' },
  { value: 'S', label: 'S Space' },
]

function emptyChannel() {
  return {
    id: '',
    p: '',
    address: '',
    delay: 0,
    timeOut: 0,
    rtuName: '',
    baud: 9600,
    parity: 'N',
    size: 8,
    stopBits: 1,
  }
}

const isSerial = computed(() => !form.address)
const title = computed(() => (isNew.value ? '新建通道' : `编辑通道 ${form.id}`))

async function load() {
  loading.value = true
  try {
    const map = (await api.listChannels()) || {}
    channels.value = Object.keys(map)
      .sort()
      .map((id) => normalizeChannel(id, map[id]))
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    loading.value = false
  }
}

async function loadProtocols() {
  try {
    protocols.value = (await api.listProtocols()) || []
  } catch (e) {
    // 拿不到协议清单不阻塞页面，用户仍可手输
    protocols.value = []
  }
}

function openCreate() {
  Object.assign(form, emptyChannel())
  isNew.value = true
  issues.value = []
  if (protocols.value.length) form.p = protocols.value[0]
  dialogVisible.value = true
}

function openEdit(row) {
  Object.assign(form, emptyChannel(), row)
  isNew.value = false
  issues.value = []
  dialogVisible.value = true
}

async function save() {
  const id = (form.id || '').trim()
  if (!id) {
    ElMessage.warning('请填写通道 ID')
    return
  }
  if (!form.p) {
    ElMessage.warning('请选择协议')
    return
  }
  if (!(form.rtuName || '').trim() && !(form.address || '').trim()) {
    ElMessage.warning('串口名和 TCP 地址至少填一个')
    return
  }

  saving.value = true
  try {
    await api.putChannel(id, channelPayload(form))
    issues.value = []
    dialogVisible.value = false
    ElMessage.success('已保存，该通道的采集任务已重建')
    await load()
  } catch (e) {
    if (e.report && e.report.issues) {
      issues.value = e.report.issues
      ElMessage.error('配置校验未通过，未写入')
    } else {
      ElMessage.error(e.message)
    }
  } finally {
    saving.value = false
  }
}

async function remove(row) {
  try {
    await ElMessageBox.confirm(
      `确定删除通道「${row.id}」？该通道上的采集任务会立即停止。`,
      '删除确认',
      { type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消' },
    )
  } catch {
    return
  }

  try {
    await api.deleteChannel(row.id)
    ElMessage.success('已删除')
    await load()
  } catch (e) {
    // 被模型引用时后端会拒绝，把原因原样展示
    ElMessage.error(e.message)
  }
}

function endpoint(row) {
  if (row.address) return row.address
  if (row.rtuName) return row.rtuName
  return '-'
}

function serialParams(row) {
  if (!row.rtuName) return '-'
  return `${row.baud} bps · ${row.size}${row.parity}${row.stopBits}`
}

onMounted(() => {
  load()
  loadProtocols()
})
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h2>通道<span class="sub">修改后立即重建该通道上的采集任务</span></h2>
      <div>
        <el-button :loading="loading" @click="load">刷新</el-button>
        <el-button type="primary" @click="openCreate">新建通道</el-button>
      </div>
    </div>

    <el-table v-loading="loading" :data="channels" border stripe empty-text="还没有通道配置">
      <el-table-column prop="id" label="ID" width="80">
        <template #default="{ row }">
          <span class="mono">{{ row.id }}</span>
        </template>
      </el-table-column>

      <el-table-column prop="p" label="协议" width="150" />

      <el-table-column label="串口 / 地址" min-width="200">
        <template #default="{ row }">
          <span class="mono">{{ endpoint(row) }}</span>
        </template>
      </el-table-column>

      <el-table-column label="串口参数" min-width="180">
        <template #default="{ row }">
          <span class="mono">{{ serialParams(row) }}</span>
        </template>
      </el-table-column>

      <el-table-column prop="delay" label="延迟(ms)" width="100" />
      <el-table-column prop="timeOut" label="超时(s)" width="100" />

      <el-table-column label="操作" width="140" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
          <el-button link type="danger" @click="remove(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="hint" style="margin-top: 12px">
      串口参数由驱动直接使用，这里不做校验。协议是否可用由后端判定。
    </div>

    <el-dialog v-model="dialogVisible" :title="title" width="620px">
      <el-alert
        v-if="issues.length"
        type="error"
        :closable="false"
        show-icon
        title="配置校验未通过"
        style="margin-bottom: 16px"
      >
        <ul class="issue-list">
          <li v-for="(is, i) in issues" :key="i">
            <strong class="mono">[{{ is.code }}]</strong> {{ is.msg }}
          </li>
        </ul>
      </el-alert>

      <el-form :model="form" label-width="110px">
        <el-form-item label="通道 ID" required>
          <el-input v-model="form.id" :disabled="!isNew" placeholder="如 1、2、meter" />
        </el-form-item>

        <el-form-item label="协议" required>
          <el-select v-model="form.p" placeholder="选择协议" style="width: 100%">
            <el-option v-for="p in protocols" :key="p" :label="p" :value="p" />
            <el-option v-if="!protocols.length" :label="form.p || '（先填协议名）'" :value="form.p" />
          </el-select>
        </el-form-item>

        <el-form-item label="串口名">
          <el-input v-model="form.rtuName" placeholder="如 /dev/ttyS7，TCP 通道留空" />
        </el-form-item>

        <el-form-item label="TCP 地址">
          <el-input v-model="form.address" placeholder="如 192.168.1.10:502，串口通道留空" />
        </el-form-item>

        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="波特率">
              <el-input-number v-model="form.baud" :min="0" :step="1200" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="校验位">
              <el-select v-model="form.parity" style="width: 100%">
                <el-option v-for="p in PARITIES" :key="p.value" :label="p.label" :value="p.value" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>

        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="数据位">
              <el-select v-model="form.size" style="width: 100%">
                <el-option v-for="n in [5, 6, 7, 8]" :key="n" :label="String(n)" :value="n" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="停止位">
              <el-select v-model="form.stopBits" style="width: 100%">
                <el-option :label="'1'" :value="1" />
                <el-option :label="'2'" :value="2" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>

        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="延迟(ms)">
              <el-input-number v-model="form.delay" :min="0" :step="50" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="超时(s)">
              <el-input-number v-model="form.timeOut" :min="0" style="width: 100%" />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>

      <el-alert
        type="info"
        :closable="false"
        show-icon
        title="保存后该通道上的采集任务会立即重建（短暂中断），其他通道不受影响。"
      />

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>
