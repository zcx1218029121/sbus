<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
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

const cfg = reactive({
  type: 'http',
  callBack: '',
  broker: '',
  username: '',
  password: '',
  reportTopic: '',
  sendTopic: '',
  receiveTopic: '',
  clientId: '',
})

let timer = null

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
    const c = r.config || {}
    Object.assign(cfg, {
      type: c.type || 'http',
      callBack: c.callBack || '',
      broker: c.broker || '',
      username: c.username || '',
      password: '',
      reportTopic: c.reportTopic || '',
      sendTopic: c.sendTopic || '',
      receiveTopic: c.receiveTopic || '',
      clientId: c.clientId || '',
    })
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    loading.value = false
  }
}

function openConfig() {
  cfg.password = ''
  dialogVisible.value = true
}

async function save() {
  saving.value = true
  try {
    const payload = {
      type: cfg.type,
      callBack: cfg.callBack,
      broker: cfg.broker,
      username: cfg.username,
      reportTopic: cfg.reportTopic,
      sendTopic: cfg.sendTopic,
      receiveTopic: cfg.receiveTopic,
      clientId: cfg.clientId,
    }
    // 留空表示沿用原密码
    if (cfg.password !== '') payload.password = cfg.password

    await api.saveNorthConfig(payload)
    dialogVisible.value = false
    ElMessage.success('已保存并生效')
    await load()
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  load()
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
        <el-button type="primary" @click="openConfig">配置</el-button>
      </div>
    </div>

    <el-alert
      v-if="!stats.enabled"
      type="info"
      show-icon
      :closable="false"
      title="北向连接层未启用"
      description="点击右上角「配置」选择传输方式与地址。"
      style="margin-bottom: 16px"
    />

    <el-row :gutter="12" style="margin-bottom: 16px">
      <el-col :span="4">
        <el-card shadow="never" class="stat">
          <div class="stat-label">传输</div>
          <div class="stat-value">{{ stats.link || '-' }}</div>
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
      <template #header><strong>当前配置</strong></template>
      <el-descriptions :column="2" border size="small">
        <el-descriptions-item label="传输方式">{{ cfg.type === 'mqtt' ? 'MQTT' : 'HTTP 回调' }}</el-descriptions-item>
        <el-descriptions-item v-if="cfg.type !== 'mqtt'" label="回调地址">
          <span class="mono">{{ cfg.callBack || '-' }}</span>
        </el-descriptions-item>
        <template v-else>
          <el-descriptions-item label="Broker"><span class="mono">{{ cfg.broker || '-' }}</span></el-descriptions-item>
          <el-descriptions-item label="上报主题"><span class="mono">{{ cfg.reportTopic || '-' }}</span></el-descriptions-item>
          <el-descriptions-item label="通知主题"><span class="mono">{{ cfg.sendTopic || '-' }}</span></el-descriptions-item>
          <el-descriptions-item label="接收主题"><span class="mono">{{ cfg.receiveTopic || '-' }}</span></el-descriptions-item>
        </template>
      </el-descriptions>
    </el-card>

    <el-dialog v-model="dialogVisible" title="北向配置" width="640px">
      <el-form label-width="120px">
        <el-form-item label="传输方式" required>
          <el-radio-group v-model="cfg.type">
            <el-radio-button value="http">HTTP 回调</el-radio-button>
            <el-radio-button value="mqtt">MQTT</el-radio-button>
          </el-radio-group>
          <div class="hint">
            HTTP：平台提供回调地址，设备主动 POST<br />
            MQTT：需要局域网内可达的 broker
          </div>
        </el-form-item>

        <template v-if="cfg.type !== 'mqtt'">
          <el-form-item label="回调地址" required>
            <el-input v-model="cfg.callBack" placeholder="如 http://192.168.1.20:8080/report" />
            <div class="hint">上报数据与分支通知都发往这个地址</div>
          </el-form-item>
        </template>

        <template v-else>
          <el-form-item label="Broker" required>
            <el-input v-model="cfg.broker" placeholder="如 tcp://192.168.1.20:1883" />
          </el-form-item>
          <el-row :gutter="12">
            <el-col :span="12">
              <el-form-item label="用户名">
                <el-input v-model="cfg.username" />
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item label="密码">
                <el-input
                  v-model="cfg.password"
                  type="password"
                  show-password
                  :placeholder="hasPassword ? '已配置，留空则不修改' : ''"
                />
              </el-form-item>
            </el-col>
          </el-row>
          <el-form-item label="ClientID">
            <el-input v-model="cfg.clientId" placeholder="留空则随机生成" />
          </el-form-item>
          <el-form-item label="上报主题" required>
            <el-input v-model="cfg.reportTopic" placeholder="采集数据主题" />
          </el-form-item>
          <el-row :gutter="12">
            <el-col :span="12">
              <el-form-item label="通知主题">
                <el-input v-model="cfg.sendTopic" placeholder="分支执行结果" />
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item label="接收主题">
                <el-input v-model="cfg.receiveTopic" placeholder="北向下发任务" />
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
