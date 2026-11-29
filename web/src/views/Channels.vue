<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../api'

const loading = ref(false)
const channels = ref([])

async function load() {
  loading.value = true
  try {
    const map = await api.listChannels()
    channels.value = Object.keys(map)
      .sort()
      .map((id) => ({ id, ...map[id] }))
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h2>通道<span class="sub">只读 —— 改串口属于部署变更</span></h2>
      <el-button :loading="loading" @click="load">刷新</el-button>
    </div>

    <el-table
      v-loading="loading"
      :data="channels"
      border
      stripe
      empty-text="还没有通道配置"
    >
      <el-table-column prop="id" label="ID" width="90">
        <template #default="{ row }">
          <span class="mono">{{ row.id }}</span>
        </template>
      </el-table-column>

      <el-table-column prop="P" label="协议" width="150" />

      <el-table-column label="串口 / 地址" min-width="220">
        <template #default="{ row }">
          <span class="mono">
            {{ row.rtu && row.rtu.name ? row.rtu.name : row.address || '-' }}
          </span>
        </template>
      </el-table-column>

      <el-table-column label="串口参数" min-width="240">
        <template #default="{ row }">
          <span v-if="row.rtu && row.rtu.name" class="mono">
            {{ row.rtu.baud }} bps · 校验 {{ row.rtu.parity || 'N' }}
          </span>
          <span v-else class="hint">-</span>
        </template>
      </el-table-column>

      <el-table-column prop="delay" label="延迟(ms)" width="110" />
      <el-table-column prop="timeOut" label="超时(s)" width="100" />
    </el-table>

    <div class="hint" style="margin-top: 12px">
      通道首次启动时从 config.toml 的 [Devices] 播种入库。修改串口参数需要
      改配置后重启，或在数据库层调整后重启。
    </div>
  </div>
</template>
