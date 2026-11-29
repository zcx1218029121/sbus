<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../api'

// 局域协同看板：成员表 + 编排任务。
//
// 现场最常问的两个问题在这里能直接回答：
//   - 从机在线吗？它挂了哪些模型？
//   - 任务跑到第几步了？卡在哪个节点上？

const loading = ref(false)
const role = ref('standalone')
const peers = ref([])
const tasks = ref([])
const auto = ref(true)
const now = ref(Date.now())

let timer = null

// 总线配置
const cfgVisible = ref(false)
const cfgSaving = ref(false)
const hasSecret = ref(false)
const defaultNodeID = ref('')
const cfg = reactive({
  role: 'standalone',
  nodeId: '',
  masterAddr: '',
  secret: '',
  heartbeatSec: 5,
  telemetrySec: 1,
  offlineQueue: 256,
})

const roleText = computed(() => {
  switch (role.value) {
    case 'master':
      return { label: '调度器 (master)', type: 'success' }
    case 'slave':
      return { label: '执行器 (slave)', type: 'warning' }
    default:
      return { label: '单机 (standalone)', type: 'info' }
  }
})

const onlineCount = computed(() => peers.value.filter((p) => p.state === 'online').length)

async function load() {
  loading.value = true
  try {
    const p = (await api.busPeers()) || {}
    role.value = p.role || 'standalone'
    peers.value = p.peers || []

    const b = (await api.listBranches(50)) || {}
    tasks.value = b.items || []
    now.value = Date.now()
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    loading.value = false
  }
}

function ago(ts) {
  if (!ts) return '-'
  const s = Math.max(0, Math.round((now.value - new Date(ts).getTime()) / 1000))
  if (s < 60) return `${s} 秒前`
  if (s < 3600) return `${Math.floor(s / 60)} 分钟前`
  return `${Math.floor(s / 3600)} 小时前`
}

function taskState(row) {
  if (row.done && row.code === 0) return { label: '完成', type: 'success' }
  if (row.code === 1) return { label: '异常结束', type: 'danger' }
  if (row.done) return { label: '已结束', type: 'info' }
  return { label: '执行中', type: 'warning' }
}

function stepState(s) {
  return s.status === 0 ? { label: '正常', type: 'success' } : { label: '异常', type: 'danger' }
}

async function openConfig() {
  try {
    const r = await api.getBusConfig()
    hasSecret.value = !!r.hasSecret
    defaultNodeID.value = r.defaultNodeId || ''
    Object.assign(cfg, {
      role: r.config?.role || 'standalone',
      nodeId: r.config?.nodeId || '',
      masterAddr: r.config?.masterAddr || '',
      secret: '',
      heartbeatSec: r.config?.heartbeatSec || 5,
      telemetrySec: r.config?.telemetrySec || 1,
      offlineQueue: r.config?.offlineQueue || 256,
    })
    cfgVisible.value = true
  } catch (e) {
    ElMessage.error(e.message)
  }
}

async function saveConfig() {
  cfgSaving.value = true
  try {
    const payload = {
      role: cfg.role,
      nodeId: cfg.nodeId,
      masterAddr: cfg.masterAddr,
      heartbeatSec: Number(cfg.heartbeatSec) || 0,
      telemetrySec: Number(cfg.telemetrySec) || 0,
      offlineQueue: Number(cfg.offlineQueue) || 0,
    }
    // 留空表示沿用原密钥
    if (cfg.secret !== '') payload.secret = cfg.secret

    await api.saveBusConfig(payload)
    cfgVisible.value = false
    ElMessage.success('已保存并生效')
    await load()
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    cfgSaving.value = false
  }
}

onMounted(() => {
  load()
  timer = setInterval(() => {
    if (auto.value) load()
  }, 2000)
})

onBeforeUnmount(() => {
  if (timer) clearInterval(timer)
})
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h2>
        局域网协同
        <el-tag :type="roleText.type" effect="plain" style="margin-left: 8px">{{ roleText.label }}</el-tag>
        <span class="sub">
          从机主动连调度器；编排任务按步骤的 des 路由到对应节点
        </span>
      </h2>
      <div>
        <el-switch v-model="auto" active-text="自动刷新" style="margin-right: 12px" />
        <el-button :loading="loading" @click="load">刷新</el-button>
        <el-button type="primary" @click="openConfig">配置</el-button>
      </div>
    </div>

    <el-alert
      v-if="role === 'standalone'"
      type="info"
      show-icon
      :closable="false"
      title="当前是单机模式"
      description="config.toml 的 [Bus] Role 未设为 master / slave，总线未启用，编排全部在本机执行。"
      style="margin-bottom: 16px"
    />

    <el-card shadow="never" style="margin-bottom: 16px">
      <template #header>
        <div style="display: flex; align-items: center; gap: 12px">
          <strong>节点成员</strong>
          <span class="hint">{{ onlineCount }} 个在线</span>
        </div>
      </template>

      <el-table :data="peers" size="small" empty-text="暂无节点接入">
        <el-table-column prop="id" label="节点" width="140">
          <template #default="{ row }"><span class="mono">{{ row.id }}</span></template>
        </el-table-column>

        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag :type="row.state === 'online' ? 'success' : 'info'" effect="plain" size="small">
              {{ row.state === 'online' ? '在线' : '离线' }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column prop="role" label="角色" width="90" />
        <el-table-column prop="remote" label="来源" width="170">
          <template #default="{ row }"><span class="mono">{{ row.remote }}</span></template>
        </el-table-column>

        <el-table-column label="持有模型" min-width="220">
          <template #default="{ row }">
            <el-tag
              v-for="it in row.inventory || []"
              :key="it.modelId"
              size="small"
              style="margin-right: 6px"
            >
              {{ it.modelId }}（{{ it.points }} 点）
            </el-tag>
            <span v-if="!(row.inventory || []).length" class="hint">-</span>
          </template>
        </el-table-column>

        <el-table-column label="最后心跳" width="110">
          <template #default="{ row }">{{ ago(row.lastSeen) }}</template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card shadow="never">
      <template #header>
        <div style="display: flex; align-items: center; gap: 12px">
          <strong>编排任务</strong>
          <span class="hint">最近 {{ tasks.length }} 个</span>
        </div>
      </template>

      <el-table :data="tasks" size="small" empty-text="还没有任务">
        <el-table-column type="expand">
          <template #default="{ row }">
            <div style="padding: 8px 24px">
              <el-table :data="row.steps" size="small" border>
                <el-table-column prop="index" label="#" width="50" />
                <el-table-column label="目标" width="150">
                  <template #default="{ row: s }">
                    <span class="mono">{{ s.des || 'local' }}</span>
                  </template>
                </el-table-column>
                <el-table-column label="状态" width="80">
                  <template #default="{ row: s }">
                    <el-tag :type="stepState(s).type" size="small" effect="plain">
                      {{ stepState(s).label }}
                    </el-tag>
                  </template>
                </el-table-column>
                <el-table-column label="结果" min-width="320">
                  <template #default="{ row: s }">
                    <span class="mono" style="word-break: break-all">{{ s.result || '-' }}</span>
                  </template>
                </el-table-column>
              </el-table>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="seq" label="任务" min-width="270" show-overflow-tooltip>
          <template #default="{ row }"><span class="mono">{{ row.seq }}</span></template>
        </el-table-column>

        <el-table-column label="状态" width="110">
          <template #default="{ row }">
            <el-tag :type="taskState(row).type" size="small" effect="plain">
              {{ taskState(row).label }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="进度" width="110">
          <template #default="{ row }">
            {{ row.done ? row.total : row.stage }} / {{ row.total }}
          </template>
        </el-table-column>

        <el-table-column prop="retry" label="重试" width="80" />

        <el-table-column label="更新时间" width="120">
          <template #default="{ row }">{{ ago(row.updatedAt) }}</template>
        </el-table-column>

        <el-table-column label="说明" min-width="200">
          <template #default="{ row }">
            <span class="hint">
              {{ row.crashed ? row.crashed + ' 个步骤异常，展开可看原因' : '全部步骤正常' }}
            </span>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="cfgVisible" title="协同配置" width="620px">
      <el-form label-width="120px">
        <el-form-item label="角色">
          <el-radio-group v-model="cfg.role">
            <el-radio-button value="standalone">单机</el-radio-button>
            <el-radio-button value="master">调度器</el-radio-button>
            <el-radio-button value="slave">执行器</el-radio-button>
          </el-radio-group>
          <div class="hint">
            单机 = 不参与总线，编排在本机执行<br />
            调度器 = 跑编排，向执行器派发步骤，汇总数据统一北向<br />
            执行器 = 只做南向采集与执行，主动连调度器
          </div>
        </el-form-item>

        <el-form-item label="节点 ID">
          <el-input v-model="cfg.nodeId" :placeholder="defaultNodeID || '默认取柜编号'" />
          <div class="hint">留空则使用柜编号（{{ defaultNodeID || '未配置' }}）</div>
        </el-form-item>

        <el-form-item v-if="cfg.role === 'slave'" label="调度器地址">
          <el-input v-model="cfg.masterAddr" placeholder="如 192.168.1.10:9999" />
          <div class="hint">调度器的 HTTP 端口，总线复用该端口</div>
        </el-form-item>

        <el-form-item v-if="cfg.role !== 'standalone'" label="总线密钥">
          <el-input
            v-model="cfg.secret"
            type="password"
            show-password
            :placeholder="hasSecret ? '已配置，留空则不修改' : '必填'"
          />
          <div class="hint">所有节点必须一致；为空则总线无法启动</div>
        </el-form-item>

        <el-row :gutter="12">
          <el-col :span="8">
            <el-form-item label="心跳(秒)">
              <el-input-number v-model="cfg.heartbeatSec" :min="1" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="上报(秒)">
              <el-input-number v-model="cfg.telemetrySec" :min="1" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="离线队列">
              <el-input-number v-model="cfg.offlineQueue" :min="16" :step="64" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>

      <el-alert
        type="info"
        :closable="false"
        show-icon
        title="保存后总线会立即按新配置重建：已经建立的连接会断开并由执行器自动重连。"
      />

      <template #footer>
        <el-button @click="cfgVisible = false">取消</el-button>
        <el-button type="primary" :loading="cfgSaving" @click="saveConfig">保存并生效</el-button>
      </template>
    </el-dialog>
  </div>
</template>
