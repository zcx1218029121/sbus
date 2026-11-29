<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../api'

const INTERVAL = 2000 // 轮询周期
const FRESH_MS = 1500 // 变化高亮持续时间

const loading = ref(false)
const models = ref([])
const selected = ref('')
const keyword = ref('')
const autoRefresh = ref(true)
const now = ref(Date.now())

// 每个点位最近一次变化：key = 模型ID|点位ID
const changedAt = new Map()
// 每个模型最后一次成功采集的时间（status==1）
const okAt = new Map()
let primed = false // 首轮不做高亮，避免一屏全闪

let pollTimer = null
let clockTimer = null
let errorShown = false // 轮询失败只提示一次，避免每 2 秒弹一次

const currentModel = computed(
  () => models.value.find((m) => m.id === selected.value) || null,
)

const visiblePoints = computed(() => {
  const pts = currentModel.value ? currentModel.value.points : []
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return pts
  return pts.filter(
    (p) =>
      p.id.toLowerCase().includes(kw) ||
      (p.name || '').toLowerCase().includes(kw) ||
      (p.des || '').toLowerCase().includes(kw),
  )
})

function keyOf(modelID, pointID) {
  return `${modelID}|${pointID}`
}

function trackStatus(list) {
  const t = Date.now()
  for (const m of list) {
    if (m.status === 1) okAt.set(m.id, t)
  }
}

function trackChanges(list) {
  const t = Date.now()
  for (const m of list) {
    for (const p of m.points) {
      const k = keyOf(m.id, p.id)
      const prev = changedAt.get(k)
      if (!prev || prev.v !== p.value || prev.s !== p.strValue) {
        changedAt.set(k, { v: p.value, s: p.strValue, at: t })
      }
    }
  }
}

async function load() {
  if (loading.value) return // 上一轮还没回来，跳过，避免请求堆叠
  loading.value = true
  try {
    const data = (await api.liveSnapshot()) || []
    trackStatus(data)
    trackChanges(data)
    models.value = data

    if (!selected.value && data.length) {
      selected.value = data[0].id
    }
    primed = true
    errorShown = false
  } catch (e) {
    // 设备断网时轮询会持续失败，这里只提示第一次
    if (!errorShown) {
      errorShown = true
      ElMessage.error(`刷新失败：${e.message}`)
    }
  } finally {
    loading.value = false
  }
}

// 当前模型是否离线（一轮下来没有任何点位成功）
const offline = computed(() => !!currentModel.value && currentModel.value.status === 0)

// 距离最后一次成功采集过去了多久
const staleText = computed(() => {
  if (!currentModel.value) return ''
  const at = okAt.get(currentModel.value.id)
  if (!at) return '尚未采集到任何数据'
  const s = Math.max(0, Math.round((now.value - at) / 1000))
  if (s < 60) return `最后一次成功采集在 ${s} 秒前`
  if (s < 3600) return `最后一次成功采集在 ${Math.floor(s / 60)} 分钟前`
  return `最后一次成功采集在 ${Math.floor(s / 3600)} 小时前`
})

function isFresh(modelID, pointID) {
  if (!primed) return false
  const rec = changedAt.get(keyOf(modelID, pointID))
  return !!rec && now.value - rec.at < FRESH_MS
}

function agoText(modelID, pointID) {
  const rec = changedAt.get(keyOf(modelID, pointID))
  if (!rec) return '-'
  const s = Math.max(0, Math.round((now.value - rec.at) / 1000))
  if (s < 60) return `${s} 秒前`
  if (s < 3600) return `${Math.floor(s / 60)} 分钟前`
  return `${Math.floor(s / 3600)} 小时前`
}

function rowClass({ row }) {
  return isFresh(selected.value, row.id) ? 'row-fresh' : ''
}

function toggleAuto() {
  if (autoRefresh.value) {
    startPolling()
  } else {
    stopPolling()
  }
}

function startPolling() {
  stopPolling()
  pollTimer = setInterval(load, INTERVAL)
}

function stopPolling() {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

function fmt(v) {
  if (Number.isInteger(v)) return String(v)
  return (Math.round(v * 1e6) / 1e6).toString()
}

onMounted(async () => {
  await load()
  startPolling()
  clockTimer = setInterval(() => {
    now.value = Date.now()
  }, 500)
})

onUnmounted(() => {
  stopPolling()
  if (clockTimer) clearInterval(clockTimer)
})
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h2>
        实时值
        <span class="sub">每 {{ INTERVAL / 1000 }} 秒刷新 · 不触发采集，只读内存快照</span>
      </h2>
      <div class="toolbar" style="margin: 0">
        <el-switch
          v-model="autoRefresh"
          active-text="自动刷新"
          @change="toggleAuto"
        />
        <el-button :loading="loading" @click="load">刷新</el-button>
      </div>
    </div>

    <el-empty
      v-if="!models.length"
      description="还没有采集到数据。设备可能未连接，或模型刚保存尚未开始采集。"
    />

    <template v-else>
      <el-alert
        v-if="offline"
        type="warning"
        show-icon
        :closable="false"
        title="设备离线"
        :description="`当前显示的是最后一次成功采集的值，${staleText}。点位值不会清零，但可能已经过期。`"
        style="margin-bottom: 12px"
      />

      <div class="toolbar">
        <el-select v-model="selected" style="width: 260px">
          <el-option
            v-for="m in models"
            :key="m.id"
            :label="`${m.id} · ${m.name || '未命名'}（${m.points.length} 点位）`"
            :value="m.id"
          />
        </el-select>

        <el-tag :type="offline ? 'danger' : 'success'" effect="plain">
          {{ offline ? '离线' : '在线' }}
        </el-tag>

        <el-input
          v-model="keyword"
          placeholder="按点位 ID / 名称 / 说明过滤"
          clearable
          style="width: 300px"
        />

        <span class="hint">
          共 {{ currentModel ? currentModel.points.length : 0 }} 个点位，
          显示 {{ visiblePoints.length }} 个
        </span>
      </div>

      <el-table
        :data="visiblePoints"
        :row-class-name="rowClass"
        border
        stripe
        size="small"
        height="calc(100vh - 220px)"
        empty-text="没有匹配的点位"
      >
        <el-table-column label="点位 ID" min-width="140">
          <template #default="{ row }">
            <span class="mono">{{ row.id }}</span>
          </template>
        </el-table-column>

        <el-table-column prop="name" label="名称" min-width="110" />
        <el-table-column prop="des" label="说明" min-width="150" />

        <el-table-column label="地址" min-width="150">
          <template #default="{ row }">
            <span class="mono">{{ row.address || '-' }}</span>
          </template>
        </el-table-column>

        <el-table-column label="值" min-width="110" align="right">
          <template #default="{ row }">
            <strong>{{ fmt(row.value) }}</strong>
            <span v-if="row.symbol" class="unit">{{ row.symbol }}</span>
          </template>
        </el-table-column>

        <el-table-column label="原始值" min-width="120">
          <template #default="{ row }">
            <span class="mono">{{ row.strValue || '-' }}</span>
          </template>
        </el-table-column>

        <el-table-column label="状态" width="100" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.code === 0" size="small" type="success" effect="plain">
              正常
            </el-tag>
            <el-tag v-else size="small" type="danger" effect="plain">
              {{ row.code }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="上报" width="80" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.er" size="small" effect="plain">是</el-tag>
            <span v-else class="hint">-</span>
          </template>
        </el-table-column>

        <el-table-column label="最近变化" width="110" align="center">
          <template #default="{ row }">
            <span class="hint">{{ agoText(selected, row.id) }}</span>
          </template>
        </el-table-column>
      </el-table>
    </template>
  </div>
</template>

<style scoped>
.unit {
  margin-left: 4px;
  color: #909399;
  font-size: 12px;
}

:deep(.row-fresh) {
  background-color: #ecf5ff !important;
  transition: background-color 0.3s;
}

:deep(.row-fresh td) {
  background-color: transparent !important;
}
</style>
