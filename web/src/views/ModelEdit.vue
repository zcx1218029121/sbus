<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api, emptyModel, emptyPoint, POINT_ACTS, POINT_TYPES } from '../api'

const route = useRoute()
const router = useRouter()

const isNew = computed(() => route.name === 'model-new')
const loading = ref(false)
const saving = ref(false)
const channels = ref({})
const form = reactive(emptyModel())
const issues = ref([])
const dirty = ref(false)

const channelOptions = computed(() =>
  Object.keys(channels.value).map((id) => ({
    value: id,
    label: `${id} · ${channels.value[id].P || '未知协议'}`,
  })),
)

function touch() {
  dirty.value = true
}

function applyModel(m) {
  Object.assign(form, emptyModel(), m)
  if (!Array.isArray(form.points)) form.points = []
  // 补齐后端可能省略的字段，避免保存时丢字段
  form.points = form.points.map((p) => ({ ...emptyPoint(), ...p }))
}

async function load() {
  loading.value = true
  try {
    const chans = await api.listChannels()
    channels.value = chans || {}

    if (!isNew.value) {
      const m = await api.getModel(route.params.id)
      applyModel(m)
    } else if (Object.keys(channels.value).length > 0) {
      // 新建时默认选第一个通道，省一次点击
      form.device = Object.keys(channels.value)[0]
    }
    dirty.value = false
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    loading.value = false
  }
}

function addPoint() {
  form.points.push(emptyPoint())
  touch()
}

function removePoint(index) {
  form.points.splice(index, 1)
  touch()
}

function setIssues(report) {
  issues.value = (report && report.issues) || []
}

async function precheck() {
  try {
    const report = await api.validateModel(form)
    if (report.errors > 0) {
      setIssues(report)
      ElMessage.warning(`预检发现 ${report.errors} 个问题`)
    } else {
      issues.value = []
      ElMessage.success('预检通过')
    }
  } catch (e) {
    if (e.report) setIssues(e.report)
    ElMessage.error(e.message)
  }
}

async function save() {
  const id = (form.id || '').trim()
  if (!id) {
    ElMessage.warning('请填写物模型 ID')
    return
  }

  saving.value = true
  try {
    await api.putModel(id, { ...form, id })
    issues.value = []
    dirty.value = false
    ElMessage.success('已保存并生效')

    if (isNew.value) {
      // 新建成功后切到编辑态，避免重复新建
      router.replace(`/models/${encodeURIComponent(id)}`)
    }
  } catch (e) {
    if (e.report) {
      setIssues(e.report)
      ElMessage.error('校验未通过，未写入')
    } else {
      ElMessage.error(e.message)
    }
  } finally {
    saving.value = false
  }
}

async function remove() {
  try {
    await ElMessageBox.confirm(
      `确定删除物模型「${form.name || form.id}」？该模型的采集任务会立即停止。`,
      '删除确认',
      { type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消' },
    )
  } catch {
    return
  }

  try {
    await api.deleteModel(form.id)
    ElMessage.success('已删除')
    router.replace('/models')
  } catch (e) {
    ElMessage.error(e.message)
  }
}

function back() {
  router.push('/models')
}

onMounted(load)
</script>

<template>
  <div class="page" v-loading="loading">
    <div class="page-head">
      <h2>
        {{ isNew ? '新建物模型' : '编辑物模型' }}
        <span class="sub mono">{{ isNew ? '' : form.id }}</span>
      </h2>
      <div class="toolbar" style="margin: 0">
        <el-button @click="back">返回</el-button>
        <el-button :disabled="isNew" type="danger" plain @click="remove">删除</el-button>
        <el-button @click="precheck">预检</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </div>
    </div>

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
          <strong class="mono">[{{ is.code }}]</strong>
          <span v-if="is.model || is.item" class="mono">
            {{ is.model }}<template v-if="is.item">/{{ is.item }}</template>
          </span>
          — {{ is.msg }}
        </li>
      </ul>
    </el-alert>

    <el-card shadow="never" style="margin-bottom: 16px">
      <el-form :model="form" label-width="110px" @input="touch">
        <el-row :gutter="16">
          <el-col :span="8">
            <el-form-item label="模型 ID" required>
              <el-input
                v-model="form.id"
                :disabled="!isNew"
                placeholder="如 0、1、meter"
                @input="touch"
              />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="名称">
              <el-input v-model="form.name" placeholder="如 电池仓 1-5" @input="touch" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="通道">
              <el-select v-model="form.device" placeholder="选择通道" style="width: 100%" @change="touch">
                <el-option
                  v-for="opt in channelOptions"
                  :key="opt.value"
                  :label="opt.label"
                  :value="opt.value"
                />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>

        <el-row :gutter="16">
          <el-col :span="8">
            <el-form-item label="采集间隔(ms)">
              <el-input-number
                v-model="form.interval"
                :min="0"
                :step="100"
                controls-position="right"
                style="width: 100%"
                @change="touch"
              />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="主动上报">
              <el-switch v-model="form.EnableReport" @change="touch" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="点位数量">
              <span class="hint">{{ form.points.length }} 个</span>
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <template #header>
        <div style="display: flex; align-items: center; justify-content: space-between">
          <span>点位（{{ form.points.length }}）</span>
          <el-button type="primary" size="small" @click="addPoint">添加点位</el-button>
        </div>
      </template>

      <el-table :data="form.points" border size="small" empty-text="还没有点位">
        <el-table-column label="点位 ID" min-width="130">
          <template #default="{ row }">
            <el-input v-model="row.id" size="small" placeholder="如 1#SOC" @input="touch" />
          </template>
        </el-table-column>

        <el-table-column label="名称" min-width="110">
          <template #default="{ row }">
            <el-input v-model="row.name" size="small" @input="touch" />
          </template>
        </el-table-column>

        <el-table-column label="说明" min-width="140">
          <template #default="{ row }">
            <el-input v-model="row.des" size="small" @input="touch" />
          </template>
        </el-table-column>

        <el-table-column label="地址" min-width="160">
          <template #default="{ row }">
            <el-input
              v-model="row.address"
              size="small"
              placeholder="如 1!400152!B!16"
              @input="touch"
            />
          </template>
        </el-table-column>

        <el-table-column label="类型" width="110">
          <template #default="{ row }">
            <el-select v-model="row.type" size="small" @change="touch">
              <el-option
                v-for="t in POINT_TYPES"
                :key="t.value"
                :label="t.label"
                :value="t.value"
              />
            </el-select>
          </template>
        </el-table-column>

        <el-table-column label="倍率" width="100">
          <template #default="{ row }">
            <el-input-number
              v-model="row.rate"
              size="small"
              :step="0.1"
              :controls="false"
              style="width: 100%"
              @change="touch"
            />
          </template>
        </el-table-column>

        <el-table-column label="读写" width="90">
          <template #default="{ row }">
            <el-select v-model="row.act" size="small" @change="touch">
              <el-option
                v-for="a in POINT_ACTS"
                :key="a.value"
                :label="a.label"
                :value="a.value"
              />
            </el-select>
          </template>
        </el-table-column>

        <el-table-column label="计算式(Lua)" min-width="200">
          <template #default="{ row }">
            <el-input
              v-model="row.ca"
              size="small"
              placeholder="可留空。如 return dm['1#SOC']/100"
              @input="touch"
            />
          </template>
        </el-table-column>

        <el-table-column label="上报" width="70" align="center">
          <template #default="{ row }">
            <el-checkbox v-model="row.er" @change="touch" />
          </template>
        </el-table-column>

        <el-table-column label="操作" width="70" fixed="right" align="center">
          <template #default="{ $index }">
            <el-button link type="danger" @click="removePoint($index)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="hint" style="margin-top: 12px">
        地址格式由驱动自己解释，这里不做校验。点位 ID 在模型内必须唯一
        —— 重复会让写入只命中其中一处。
      </div>
    </el-card>
  </div>
</template>
