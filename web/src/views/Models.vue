<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'

const router = useRouter()
const loading = ref(false)
const models = ref([])

async function load() {
  loading.value = true
  try {
    models.value = await api.listModels()
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    loading.value = false
  }
}

function create() {
  router.push('/models/new')
}

function edit(row) {
  router.push(`/models/${encodeURIComponent(row.id)}`)
}

async function remove(row) {
  try {
    await ElMessageBox.confirm(
      `确定删除物模型「${row.name || row.id}」？删除后该模型的采集任务会立即停止。`,
      '删除确认',
      { type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消' },
    )
  } catch {
    return // 取消
  }

  try {
    await api.deleteModel(row.id)
    ElMessage.success('已删除')
    await load()
  } catch (e) {
    ElMessage.error(e.message)
  }
}

function pointCount(row) {
  return row.points ? row.points.length : 0
}

function computedCount(row) {
  return (row.points || []).filter((p) => p.ca).length
}

onMounted(load)
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h2>物模型<span class="sub">配置以数据库为准，保存后立即生效</span></h2>
      <div>
        <el-button :loading="loading" @click="load">刷新</el-button>
        <el-button type="primary" @click="create">新建物模型</el-button>
      </div>
    </div>

    <el-table
      v-loading="loading"
      :data="models"
      border
      stripe
      empty-text="还没有物模型，点击右上角「新建物模型」开始"
    >
      <el-table-column prop="id" label="ID" width="160">
        <template #default="{ row }">
          <span class="mono">{{ row.id }}</span>
        </template>
      </el-table-column>

      <el-table-column prop="name" label="名称" min-width="140" />

      <el-table-column prop="device" label="通道" width="100">
        <template #default="{ row }">
          <el-tag size="small" effect="plain">{{ row.device || '-' }}</el-tag>
        </template>
      </el-table-column>

      <el-table-column label="点位" width="120">
        <template #default="{ row }">
          {{ pointCount(row) }}
          <span v-if="computedCount(row)" class="hint">
            （计算 {{ computedCount(row) }}）
          </span>
        </template>
      </el-table-column>

      <el-table-column prop="interval" label="间隔(ms)" width="110" />

      <el-table-column label="主动上报" width="110">
        <template #default="{ row }">
          <el-tag
            size="small"
            :type="row.EnableReport ? 'success' : 'info'"
            effect="plain"
          >
            {{ row.EnableReport ? '开启' : '关闭' }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column label="操作" width="150" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="edit(row)">编辑</el-button>
          <el-button link type="danger" @click="remove(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>
  </div>
</template>
