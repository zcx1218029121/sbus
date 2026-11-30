<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'

// 北向连接层：传输状态 + 配置。
//
// 配置存库，页面改完即时生效（关闭旧连接、按新配置重建 Link 与 Gateway）。

const loading = ref(false)
const saving = ref(false)
const stats = ref({ enabled: false })
const hasPassword = ref(false)
const auto = ref(true)
const dialogVisible = ref(false)
const channelSaving = ref(false)
const channels = ref([])
const editingChannel = ref(null)

const channelForm = reactive({
  type: 'http',
  tcpAddr: '',
  tcpCodec: 'line',
  callBack: '',
  broker: '',
  username: '',
  password: '',
  reportTopic: '',
  sendTopic: '',
  receiveTopic: '',
  clientId: '',
})

const DEMO_SCRIPTS = {
  in: `-- msg: 平台报文（已 JSON 解码）；topic: 实际主题
-- 返回标准任务表；返回 nil 表示不处理这条消息
return {
  Seq = msg.orderNo,
  Opt = 0,
  MaxRetry = 2,
  Params = '{}',
  Branch = {
    { Index = 0, Des = "local", Script = "return resp.ok()" },
  },
}`,
  out: `-- msg: 标准报文；kind: report（采集上报）/ notice（分支通知）
-- 返回 { topic=..., data=... }，或它的数组；返回 nil 表示不发
return {
  topic = "platform/report",
  data = {
    orderNo = msg.Seq,
    payload = msg.Branch,
  },
}`,
}

const REPORT_SCRIPT_DEMO = `-- models: 本轮采集值（含真实点位 ID 与 meta）
-- gid: 终端编号；now: Unix 秒
local out = {}
for _, m in ipairs(models) do
  for _, p in ipairs(m.points) do
    out[#out+1] = { code = p.id, value = p.value, grp = p.meta and p.meta.g or "" }
  end
end
return { topic = "platform/report", data = { gid = gid, points = out } }`

let timer = null

// 上报节奏
const reportCfg = reactive({ fullIntervalSec: 0, changeIntervalSec: 0, fullModels: [], script: '' })
const reportSaving = ref(false)
const reportTesting = ref(false)
const reportTestResult = ref(null)
const allModels = ref([])
const codecs = ref([])
const codecFrames = ref([])

// 主题适配
const topics = ref([])
const topicVisible = ref(false)
const topicSaving = ref(false)
const topicTesting = ref(false)
const editingTopic = ref(null)
const testSample = ref('')
const testResult = ref(null)
const topicForm = reactive({
  channel: '',
  direction: 'in',
  topic: '',
  script: '',
  note: '',
  enabled: true,
})

const stateTag = computed(() => {
  const s = stats.value.state
  if (!stats.value.enabled) return { label: '未启用', type: 'info' }
  if (s === 'online') return { label: '在线', type: 'success' }
  if (s === 'backoff') return { label: '重试中', type: 'danger' }
  return { label: s || '未知', type: 'warning' }
})

async function load() {
  loading.value = true
  try {
    const r = await api.getNorthConfig()
    stats.value = r.stats || { enabled: false }
    hasPassword.value = !!r.hasPassword
    // 通道配置由 loadChannels 单独维护，这里只更新统计
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    loading.value = false
  }
}

function blankChannel(name) {
  return {
    name: name || '',
    enabled: true,
    type: 'http',
    tcpAddr: '',
    tcpCodec: 'line',
    callBack: '',
    broker: '',
    username: '',
    password: '',
    reportTopic: '',
    sendTopic: '',
    receiveTopic: '',
    clientId: '',
    reportScript: '',
    reportIntervalSec: 0,
  }
}

function openChannelCreate() {
  editingChannel.value = null
  Object.assign(channelForm, blankChannel(''))
  dialogVisible.value = true
}

function openChannelEdit(row) {
  editingChannel.value = row
  Object.assign(channelForm, blankChannel(row.name), {
    enabled: row.enabled,
    type: row.type || 'http',
    tcpAddr: row.tcpAddr || '',
    tcpCodec: row.tcpCodec || 'line',
    callBack: row.callBack || '',
    broker: row.broker || '',
    username: row.username || '',
    reportTopic: row.reportTopic || '',
    sendTopic: row.sendTopic || '',
    receiveTopic: row.receiveTopic || '',
    clientId: row.clientId || '',
    reportScript: row.reportScript || '',
    reportIntervalSec: row.reportIntervalSec || 0,
    password: '', // 留空表示不改
  })
  dialogVisible.value = true
}

async function loadChannels() {
  try {
    const r = await api.listNorthChannels()
    channels.value = (r && r.items) || []
  } catch (e) {
    ElMessage.error(e.message)
  }
}

async function save() {
  if (!channelForm.name.trim()) {
    ElMessage.warning('通道名不能为空')
    return
  }
  channelSaving.value = true
  try {
    const payload = { ...channelForm }
    if (payload.password === '') delete payload.password
    await api.saveNorthChannel(payload)
    dialogVisible.value = false
    ElMessage.success('已保存并生效')
    await loadChannels()
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    channelSaving.value = false
  }
}

// 链路状态 → 标签样式
function stateOf(state) {
  switch (state) {
    case 'online':
      return { type: 'success', label: '在线' }
    case 'connecting':
      return { type: 'warning', label: '连接中' }
    case 'backoff':
      return { type: 'warning', label: '重连中' }
    default:
      return { type: 'info', label: '已关闭' }
  }
}

// 列表里直接启停，不用进弹窗
async function toggleChannel(row, enabled) {
  try {
    await api.saveNorthChannel({
      name: row.name,
      enabled,
      type: row.type,
      tcpAddr: row.tcpAddr,
      tcpCodec: row.tcpCodec,
      callBack: row.callBack,
      broker: row.broker,
      username: row.username,
      reportTopic: row.reportTopic,
      sendTopic: row.sendTopic,
      receiveTopic: row.receiveTopic,
      clientId: row.clientId,
      reportScript: row.reportScript,
      reportIntervalSec: row.reportIntervalSec,
    })
    ElMessage.success(enabled ? `通道 ${row.name} 已启用` : `通道 ${row.name} 已停用`)
    await loadChannels()
  } catch (e) {
    ElMessage.error(e.message)
    await loadChannels()
  }
}

async function removeChannel(row) {
  try {
    await ElMessageBox.confirm(`删除通道「${row.name}」？它的入站规则会一并删除。`, '删除确认', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  try {
    await api.deleteNorthChannel(row.id)
    ElMessage.success('已删除')
    await loadChannels()
  } catch (e) {
    ElMessage.error(e.message)
  }
}

function typeLabel(t) {
  if (t === 'mqtt') return 'MQTT'
  if (t === 'tcp') return '裸 TCP'
  if (t === 'iec104') return 'IEC 104'
  return 'HTTP 回调'
}

async function loadReport() {
  try {
    const c = await api.getReportConfig()
    Object.assign(reportCfg, {
      fullIntervalSec: c.fullIntervalSec ?? 0,
      changeIntervalSec: c.changeIntervalSec ?? 0,
      fullModels: c.fullModels || [],
      script: c.script || '',
    })
    // 全量上报读的是实时库，从机汇总上来的模型也在其中，
    // 所以这里要列出远端模型（标注归属节点），而不是只看本机配置。
    const po = await api.pointOptions()
    allModels.value = ((po && po.items) || []).map((m) => ({
      value: m.id,
      label: `${m.id}${m.name ? ' · ' + m.name : ''}${m.local === false && m.node ? `（${m.node}）` : ''}`,
    }))
  } catch (e) {
    ElMessage.error(e.message)
  }
}

async function testReportScript() {
  if (!reportCfg.script.trim()) {
    ElMessage.warning('请先填写报文脚本')
    return
  }
  reportTesting.value = true
  reportTestResult.value = null
  try {
    reportTestResult.value = await api.testReportScript(reportCfg.script)
  } catch (e) {
    reportTestResult.value = { error: e.message }
  } finally {
    reportTesting.value = false
  }
}

async function saveReport() {
  reportSaving.value = true
  try {
    await api.saveReportConfig({
      fullIntervalSec: Number(reportCfg.fullIntervalSec) || 0,
      changeIntervalSec: Number(reportCfg.changeIntervalSec) || 0,
      fullModels: reportCfg.fullModels,
      script: reportCfg.script,
    })
    ElMessage.success('已保存并生效')
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    reportSaving.value = false
  }
}

async function loadCodecs() {
  try {
    const r = await api.northCodecs()
    codecs.value = ((r && r.items) || []).map((x) => (typeof x === 'string' ? x : x.name))
    codecFrames.value = (r && r.items) || []
  } catch (e) {
    // 老后端没有这个接口时忽略，下拉仍可手工输入
  }
}

// 当前规则所属通道；选了 104 通道时，订阅主题可以直接按命令类型填
const currentChannel = computed(() => {
  if (!topicForm.channel) return null
  return channels.value.find((c) => c.name === topicForm.channel) || null
})

const isIec104Channel = computed(() => currentChannel.value?.type === 'iec104')

// 104 的设备侧命令类型（与后端 iec104.Commands 对齐）
const IEC104_COMMANDS = [
  { name: 'sc', label: '单命令' },
  { name: 'dc', label: '双命令' },
  { name: 'rc', label: '步调节' },
  { name: 'se_na', label: '设定值·归一' },
  { name: 'se_nb', label: '设定值·标度' },
  { name: 'se_nc', label: '设定值·浮点' },
]

// 主题即 "接收主题/命令类型"
function fillCmdTopic(cmd) {
  const base = currentChannel.value?.receiveTopic || 'grid'
  topicForm.topic = cmd ? `${base}/${cmd}` : base
}

// 当前协议声明的帧类型：有声明就列出来，编辑规则时照着写 通道/kind
const currentFrames = computed(() => {
  const c = codecFrames.value.find((x) => x && x.name === channelForm.tcpCodec)
  return (c && c.frames) || []
})

async function loadTopics() {
  try {
    const r = await api.listNorthTopics()
    topics.value = (r && r.items) || []
  } catch (e) {
    ElMessage.error(e.message)
  }
}

function openTopicCreate() {
  editingTopic.value = null
  Object.assign(topicForm, {
    channel: '',
    direction: 'in',
    topic: '',
    script: DEMO_SCRIPTS.in,
    note: '',
    enabled: true,
  })
  testSample.value = ''
  testResult.value = null
  topicVisible.value = true
}

function openTopicEdit(row) {
  editingTopic.value = row
  Object.assign(topicForm, {
    channel: row.channel || '',
    direction: row.direction,
    topic: row.topic,
    script: row.script,
    note: row.note,
    enabled: row.enabled,
  })
  testSample.value = ''
  testResult.value = null
  topicVisible.value = true
}

function onDirectionChange() {
  topicForm.script = DEMO_SCRIPTS[topicForm.direction] || ''
  testResult.value = null
}

async function saveTopic() {
  topicSaving.value = true
  try {
    const payload = {
      channel: topicForm.channel,
      direction: topicForm.direction,
      topic: topicForm.topic,
      script: topicForm.script,
      note: topicForm.note,
      enabled: topicForm.enabled,
    }
    if (editingTopic.value) {
      await api.updateNorthTopic(editingTopic.value.id, payload)
    } else {
      await api.createNorthTopic(payload)
    }
    topicVisible.value = false
    ElMessage.success('已保存并生效')
    await loadTopics()
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    topicSaving.value = false
  }
}

async function removeTopic(row) {
  try {
    await ElMessageBox.confirm(`确定删除这条适配规则？`, '删除确认', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  try {
    await api.deleteNorthTopic(row.id)
    ElMessage.success('已删除')
    await loadTopics()
  } catch (e) {
    ElMessage.error(e.message)
  }
}

async function runTest() {
  topicTesting.value = true
  testResult.value = null
  try {
    testResult.value = await api.testNorthTopic({
      direction: topicForm.direction,
      topic: topicForm.topic,
      script: topicForm.script,
      sample: testSample.value,
    })
  } catch (e) {
    testResult.value = { error: e.message }
  } finally {
    topicTesting.value = false
  }
}

onMounted(() => {
  load()
  loadChannels()
  loadTopics()
  loadCodecs()
  loadReport()
  timer = setInterval(() => {
    if (auto.value) load()
  }, 3000)
})

onBeforeUnmount(() => {
  if (timer) clearInterval(timer)
})
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h2>
        北向连接
        <el-tag :type="stateTag.type" effect="plain" style="margin-left: 8px">{{ stateTag.label }}</el-tag>
        <span class="sub">数据上报与分支通知的出口；断线时先进队列，恢复后按序补发</span>
      </h2>
      <div>
        <el-switch v-model="auto" active-text="自动刷新" style="margin-right: 12px" />
        <el-button :loading="loading" @click="load">刷新</el-button>
        <el-button type="primary" @click="openChannelCreate">新增应用</el-button>
      </div>
    </div>

    <el-alert
      v-if="!stats.enabled"
      type="info"
      show-icon
      :closable="false"
      title="北向连接层未启用"
      description="点右上角「新增应用」添加平台。"
      style="margin-bottom: 16px"
    />

    <el-row :gutter="12" style="margin-bottom: 16px">
      <el-col :span="4">
        <el-card shadow="never" class="stat">
          <div class="stat-label">传输</div>
          <div class="stat-value">{{ stats.link === 'multi' ? '多应用' : (stats.link || '-') }}</div>
          <div v-if="stats.apps" class="hint">在线 {{ stats.online || 0 }} / 共 {{ stats.apps }}</div>
        </el-card>
      </el-col>
      <el-col :span="4">
        <el-card shadow="never" class="stat">
          <div class="stat-label">队列</div>
          <div class="stat-value" :class="{ warn: stats.queued > 0 }">{{ stats.queued ?? 0 }}</div>
        </el-card>
      </el-col>
      <el-col :span="4">
        <el-card shadow="never" class="stat">
          <div class="stat-label">已发送</div>
          <div class="stat-value">{{ stats.sent ?? 0 }}</div>
        </el-card>
      </el-col>
      <el-col :span="4">
        <el-card shadow="never" class="stat">
          <div class="stat-label">失败</div>
          <div class="stat-value" :class="{ warn: stats.failed > 0 }">{{ stats.failed ?? 0 }}</div>
        </el-card>
      </el-col>
      <el-col :span="4">
        <el-card shadow="never" class="stat">
          <div class="stat-label">丢弃</div>
          <div class="stat-value" :class="{ warn: stats.dropped > 0 }">{{ stats.dropped ?? 0 }}</div>
        </el-card>
      </el-col>
      <el-col :span="4">
        <el-card shadow="never" class="stat">
          <div class="stat-label">去重</div>
          <div class="stat-value">{{ stats.deduped ?? 0 }}</div>
        </el-card>
      </el-col>
    </el-row>

    <el-card shadow="never">
      <template #header>
        <div style="display: flex; align-items: center; gap: 12px">
          <strong>上报应用</strong>
          <span class="hint">一个平台一个应用：连接 + codec + handler + 自己的定时捞取脚本</span>
        </div>
      </template>

      <el-table :data="channels" size="small" empty-text="还没有应用，点右上角「新增应用」">
        <el-table-column prop="name" label="应用" width="140">
          <template #default="{ row }"><span class="mono">{{ row.name }}</span></template>
        </el-table-column>

        <el-table-column label="传输" width="110">
          <template #default="{ row }">
            <el-tag size="small" effect="plain">{{ typeLabel(row.type) }}</el-tag>
          </template>
        </el-table-column>

        <el-table-column label="地址" min-width="220">
          <template #default="{ row }">
            <span class="mono">{{ row.type === 'mqtt' ? row.broker : (row.type === 'tcp' || row.type === 'iec104') ? row.tcpAddr : row.callBack }}</span>
            <span v-if="row.type === 'tcp'" class="hint" style="margin-left: 8px">{{ row.tcpCodec || 'line' }}</span>
          </template>
        </el-table-column>

        <el-table-column label="接收主题" min-width="120">
          <template #default="{ row }"><span class="mono">{{ row.receiveTopic || '-' }}</span></template>
        </el-table-column>

        <el-table-column label="状态" width="110">
          <template #default="{ row }">
            <el-tag v-if="row.state" :type="stateOf(row.state).type" size="small" effect="plain">
              {{ stateOf(row.state).label }}
            </el-tag>
            <span v-else class="hint">未运行</span>
          </template>
        </el-table-column>

        <el-table-column label="已发送 / 失败" width="130" align="center">
          <template #default="{ row }">
            <span class="mono">{{ row.sent || 0 }}</span>
            <span class="hint"> / </span>
            <span class="mono" :style="row.failed ? 'color:#f56c6c' : ''">{{ row.failed || 0 }}</span>
          </template>
        </el-table-column>

        <el-table-column label="启用" width="80" align="center">
          <template #default="{ row }">
            <el-switch :model-value="row.enabled" size="small" @change="(v) => toggleChannel(row, v)" />
          </template>
        </el-table-column>

        <el-table-column label="操作" width="130" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openChannelEdit(row)">编辑</el-button>
            <el-button link type="danger" @click="removeChannel(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card shadow="never" style="margin-top: 16px">
      <template #header>
        <div style="display: flex; align-items: center; gap: 12px">
          <strong>上报节奏</strong>
          <span class="hint">
            改的是「系统·全量上报」「系统·变化上报」两个任务的间隔，改完立即生效
          </span>
        </div>
      </template>

      <el-form label-width="130px">
        <el-row :gutter="12">
          <el-col :span="8">
            <el-form-item label="全量上报间隔">
              <el-input-number v-model="reportCfg.fullIntervalSec" :min="0" :step="5" controls-position="right" style="width: 100%" />
              <div class="hint">秒；0 表示停用该上报任务</div>
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="变化上报间隔">
              <el-input-number v-model="reportCfg.changeIntervalSec" :min="0" :step="1" controls-position="right" style="width: 100%" />
              <div class="hint">秒；0 表示停用该上报任务</div>
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label=" ">
              <el-button type="primary" :loading="reportSaving" @click="saveReport">保存</el-button>
            </el-form-item>
          </el-col>
        </el-row>

        <el-form-item label="报文脚本">
          <el-input
            v-model="reportCfg.script"
            type="textarea"
            :rows="8"
            class="mono"
            :placeholder="REPORT_SCRIPT_DEMO"
          />
          <div class="hint">
            留空则使用内置格式（按 <code class="mono">meta.type</code> / <code class="mono">meta.device</code> 分组，
            点位 ID 会被压成序号）。填了脚本就用它从**原始采集值**组装报文<br />
            入参：<code class="mono">models</code>（模型与点位，含 meta）、<code class="mono">gid</code>、<code class="mono">now</code>；
            返回 <code class="mono">{topic=..., data=...}</code> 或其数组，返回 nil 表示本轮不发
          </div>

          <div style="display: flex; align-items: center; gap: 12px; margin-top: 8px">
            <el-button size="small" :loading="reportTesting" @click="testReportScript">
              试运行（用当前实时值）
            </el-button>
            <span class="hint">不写入设备、不真的发送，只看组出来的报文</span>
          </div>

          <pre v-if="reportTestResult" class="test-out mono">{{ JSON.stringify(reportTestResult, null, 2) }}</pre>
        </el-form-item>

        <el-form-item label="全量上报模型">
          <el-select v-model="reportCfg.fullModels" multiple filterable allow-create style="width: 100%" placeholder="不选则全部走变化上报">
            <el-option v-for="m in allModels" :key="m.value" :label="m.label" :value="m.value" />
          </el-select>
          <div class="hint">这里选中的模型按固定间隔整包上报；其余模型只在数据变化时上报</div>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never" style="margin-top: 16px">
      <template #header>
        <div style="display: flex; align-items: center; justify-content: space-between">
          <div style="display: flex; align-items: center; gap: 12px">
            <strong>主题适配</strong>
            <span class="hint">平台报文 ↔ 标准报文；新平台加一条规则即可，不用改代码</span>
          </div>
          <el-button size="small" type="primary" @click="openTopicCreate">新增规则</el-button>
        </div>
      </template>

      <el-table :data="topics" size="small" empty-text="还没有适配规则，入站按标准报文解析、出站走默认主题">
        <el-table-column label="方向" width="90">
          <template #default="{ row }">
            <el-tag :type="row.direction === 'in' ? 'success' : 'warning'" size="small" effect="plain">
              {{ row.direction === 'in' ? '入站' : '出站' }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="应用" width="110">
          <template #default="{ row }">
            <el-tag v-if="row.channel" size="small" effect="plain">{{ row.channel }}</el-tag>
            <span v-else class="hint">全部</span>
          </template>
        </el-table-column>

        <el-table-column label="主题" min-width="200">
          <template #default="{ row }">
            <span class="mono">{{ row.topic || '（所有出站消息）' }}</span>
          </template>
        </el-table-column>

        <el-table-column prop="note" label="说明" min-width="160" />

        <el-table-column label="启用" width="70" align="center">
          <template #default="{ row }">
            <el-tag :type="row.enabled ? 'success' : 'info'" size="small" effect="plain">
              {{ row.enabled ? '是' : '否' }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="操作" width="130" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openTopicEdit(row)">编辑</el-button>
            <el-button link type="danger" @click="removeTopic(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="topicVisible" :title="editingTopic ? '编辑适配规则' : '新增适配规则'" width="760px" top="6vh">
      <el-form label-width="100px">
        <el-form-item label="所属应用">
          <el-select v-model="topicForm.channel" clearable placeholder="留空 = 对所有应用生效" style="width: 260px">
            <el-option v-for="c in channels" :key="c.name" :label="c.name" :value="c.name" />
          </el-select>
        </el-form-item>

        <el-form-item label="方向">
          <el-radio-group v-model="topicForm.direction" @change="onDirectionChange">
            <el-radio-button value="in">入站（平台 → 标准）</el-radio-button>
            <el-radio-button value="out">出站（标准 → 平台）</el-radio-button>
          </el-radio-group>
        </el-form-item>

        <el-form-item v-if="isIec104Channel" label="命令类型">
          <el-select
            :model-value="topicForm.topic.split('/')[1] || ''"
            style="width: 200px"
            @change="(v) => fillCmdTopic(v)"
          >
            <el-option label="全部命令（通道/+）" value="" />
            <el-option v-for="c in IEC104_COMMANDS" :key="c.name" :label="`${c.name} · ${c.label}`" :value="c.name" />
          </el-select>
          <span class="hint" style="margin-left: 8px">
            104 装置侧一个连接上会收到多种命令，这里选哪种就只接哪种
          </span>
        </el-form-item>

        <el-form-item :label="topicForm.direction === 'in' ? '订阅主题' : '目标主题'">
          <el-input
            v-model="topicForm.topic"
            :placeholder="topicForm.direction === 'in'
              ? (isIec104Channel ? '接收主题或 接收主题/命令类型，如 grid/sc' : '如 platform/+/cmd，支持 + 与 # 通配')
              : '留空则沿用脚本返回的 topic'"
          />
        </el-form-item>

        <el-form-item label="说明">
          <el-input v-model="topicForm.note" placeholder="如 新平台 V2 关单指令" />
        </el-form-item>

        <el-form-item label="转换脚本">
          <el-input v-model="topicForm.script" type="textarea" :rows="10" class="mono" />
          <div class="hint">
            <b>入站</b>：入参 <code class="mono">msg</code>（平台报文/命令体）、<code class="mono">topic</code>、
            <code class="mono">raw</code>、<code class="mono">gid</code>、<code class="mono">session</code>。<br />
            返回<b>标准任务表</b>（会创建一次执行）；返回 <code class="mono">nil</code> 表示不处理。<br />
            <b>要发报文必须显式调用 <code class="mono">send(topic, {...})</code></b>——返回值不等于发送。<br />
            <br />
            <b>出站</b>：入参 <code class="mono">msg</code>（标准报文）、<code class="mono">kind</code>（report/notice）；<br />
            返回 <code class="mono">{topic=..., data=...}</code> 或其数组——<b>出站的返回值就是发送内容</b>。
          </div>
        </el-form-item>

        <el-form-item label="启用">
          <el-switch v-model="topicForm.enabled" />
        </el-form-item>

        <el-divider content-position="left">试运行</el-divider>

        <el-form-item label="样例报文">
          <el-input
            v-model="testSample"
            type="textarea"
            :rows="6"
            class="mono"
            placeholder='粘贴一段平台报文，如 {"orderNo":"A1","action":"close"}'
          />
        </el-form-item>

        <el-form-item label=" ">
          <el-button :loading="topicTesting" @click="runTest">运行</el-button>
        </el-form-item>

        <el-form-item v-if="testResult" label="结果">
          <pre class="test-out mono">{{ JSON.stringify(testResult, null, 2) }}</pre>
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="topicVisible = false">取消</el-button>
        <el-button type="primary" :loading="topicSaving" @click="saveTopic">保存并生效</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="dialogVisible" :title="editingChannel ? '编辑应用' : '新增应用'" width="680px">
      <el-form label-width="120px">
        <el-form-item label="应用名" required>
          <el-input v-model="channelForm.name" placeholder="如 local / cloud" style="width: 260px" />
          <span class="hint" style="margin-left: 8px">入站规则按应用名归属</span>
        </el-form-item>

        <el-form-item label="启用">
          <el-switch v-model="channelForm.enabled" />
        </el-form-item>

        <el-form-item label="传输方式" required>
          <el-radio-group v-model="channelForm.type">
            <el-radio-button value="http">HTTP 回调</el-radio-button>
            <el-radio-button value="mqtt">MQTT</el-radio-button>
            <el-radio-button value="tcp">裸 TCP</el-radio-button>
            <el-radio-button value="iec104">IEC 104</el-radio-button>
          </el-radio-group>
          <div class="hint">
            HTTP：平台提供回调地址，设备主动 POST<br />
            MQTT：需要局域网内可达的 broker<br />
            IEC 104：本机做装置，等调度主站来连
          </div>
        </el-form-item>

        <el-form-item v-if="channelForm.type === 'tcp' || channelForm.type === 'iec104'" label="对端地址" required>
          <el-input
            v-model="channelForm.tcpAddr"
            :placeholder="channelForm.type === 'iec104' ? '监听地址，如 :2404' : '如 192.168.1.20:9000'"
          />
        </el-form-item>

        <el-form-item v-if="channelForm.type === 'iec104'" label="装置侧">
          <div class="hint">
            本机作为 IEC 104 装置（服务端），等电网调度主站来连接并召唤。<br />
            接收主题即逻辑通道名，入站规则可写 <code class="mono">通道/sc</code>、
            <code class="mono">通道/dc</code>…（sc/dc/rc/se_na/se_nb/se_nc）只接某类命令，
            写 <code class="mono">通道/+</code> 全接
          </div>
        </el-form-item>

        <el-form-item v-if="channelForm.type === 'tcp'" label="解析协议">
          <el-select v-model="channelForm.tcpCodec" style="width: 260px" filterable allow-create>
            <el-option v-for="c in codecs" :key="c" :label="c" :value="c" />
          </el-select>
          <div class="hint">
            裸 TCP 只负责连接，分帧由解析协议决定；私有协议在
            <code class="mono">internal/seam/codec.go</code> 注册后即可在此选用。
            一个连接上跑多种帧时，codec 会给出帧类型，入站规则可写
            <code class="mono">通道名/帧类型</code> 只接其中一类，写
            <code class="mono">通道名/+</code> 全接
            <div v-if="currentFrames.length" style="margin-top: 6px">
              本协议声明的帧类型：
              <el-tag v-for="f in currentFrames" :key="f.kind" size="small" effect="plain" style="margin-right: 6px">
                {{ f.kind }}
              </el-tag>
            </div>
          </div>
        </el-form-item>

        <el-form-item label="上报间隔">
          <el-input-number v-model="channelForm.reportIntervalSec" :min="0" :step="5" controls-position="right" style="width: 160px" />
          <span class="hint" style="margin-left: 8px">
            秒；0 表示不自动上报（只响应主站召唤）。会生成一个「上报·通道名」任务
          </span>
        </el-form-item>

        <el-form-item label="上报脚本">
          <el-input
            v-model="channelForm.reportScript"
            type="textarea"
            :rows="6"
            class="mono"
            placeholder="留空则用全局上报脚本；填了就由这条通道自己从原始采集值组装"
          />
          <div class="hint">
            每条通道可以有自己的报文形状：<b>通道 + 脚本 = 对接一个平台的完整应用</b>。<br />
            入参 <code class="mono">models</code>（原始采集值，含 meta）、<code class="mono">gid</code>、<code class="mono">now</code>；
            返回 <code class="mono">{topic=..., data=...}</code> 或其数组
          </div>
        </el-form-item>

        <template v-if="channelForm.type === 'http'">
          <el-form-item label="回调地址" required>
            <el-input v-model="channelForm.callBack" placeholder="如 http://192.168.1.20:8080/report" />
            <div class="hint">上报数据与分支通知都发往这个地址</div>
          </el-form-item>
        </template>

        <template v-if="channelForm.type === 'mqtt'">
          <el-form-item label="Broker" required>
            <el-input v-model="channelForm.broker" placeholder="如 tcp://192.168.1.20:1883" />
          </el-form-item>
          <el-row :gutter="12">
            <el-col :span="12">
              <el-form-item label="用户名">
                <el-input v-model="channelForm.username" />
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item label="密码">
                <el-input
                  v-model="channelForm.password"
                  type="password"
                  show-password
                  :placeholder="hasPassword ? '已配置，留空则不修改' : ''"
                />
              </el-form-item>
            </el-col>
          </el-row>
          <el-form-item label="ClientID">
            <el-input v-model="channelForm.clientId" placeholder="留空则随机生成" />
          </el-form-item>
          <el-form-item label="上报主题" required>
            <el-input v-model="channelForm.reportTopic" placeholder="采集数据主题" />
          </el-form-item>
          <el-row :gutter="12">
            <el-col :span="12">
              <el-form-item label="通知主题">
                <el-input v-model="channelForm.sendTopic" placeholder="分支执行结果" />
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item label="接收主题">
                <el-input v-model="channelForm.receiveTopic" placeholder="北向下发任务" />
              </el-form-item>
            </el-col>
          </el-row>
        </template>
      </el-form>

      <el-alert
        type="info"
        :closable="false"
        show-icon
        title="保存后连接会立即重建：队列中的待发数据会保留，正在进行的发送可能重试。"
      />

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存并生效</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.test-out {
  background: #f5f7fa;
  border-radius: 4px;
  padding: 8px;
  width: 100%;
  max-height: 220px;
  overflow: auto;
  font-size: 12px;
  margin: 0;
}

.stat {
  text-align: center;
}

.stat-label {
  font-size: 12px;
  color: #909399;
  margin-bottom: 6px;
}

.stat-value {
  font-size: 20px;
  font-weight: 600;
  color: #303133;
}

.stat-value.warn {
  color: #e6a23c;
}
</style>
