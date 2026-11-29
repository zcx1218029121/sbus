<script setup>
import { onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { api, resetSessionCache } from '../api'

const route = useRoute()
const router = useRouter()

const loading = ref(false)
const needLogin = ref(true)
const form = reactive({ username: '', password: '' })

async function submit() {
  if (!form.username.trim() || !form.password) {
    ElMessage.warning('请输入用户名和密码')
    return
  }
  loading.value = true
  try {
    await api.login(form.username.trim(), form.password)
    resetSessionCache()
    ElMessage.success('登录成功')
    const to = typeof route.query.redirect === 'string' ? route.query.redirect : '/'
    router.replace(to)
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  try {
    const s = await api.me()
    needLogin.value = !!s.authEnabled
    if (!s.authEnabled) {
      // 未配置账号密码：不需要登录
      router.replace('/')
    }
  } catch {
    // 忽略，按需要登录处理
  }
})
</script>

<template>
  <div class="login-wrap">
    <el-card class="login-card" shadow="always">
      <div class="brand">
        <div class="brand-name">SBUS</div>
        <div class="brand-sub">设备总线控制台</div>
      </div>

      <el-form :model="form" @submit.prevent="submit">
        <el-form-item>
          <el-input
            v-model="form.username"
            size="large"
            placeholder="用户名"
            autocomplete="username"
            @keyup.enter="submit"
          />
        </el-form-item>
        <el-form-item>
          <el-input
            v-model="form.password"
            size="large"
            type="password"
            show-password
            placeholder="密码"
            autocomplete="current-password"
            @keyup.enter="submit"
          />
        </el-form-item>
        <el-button
          type="primary"
          size="large"
          style="width: 100%"
          :loading="loading"
          :disabled="!needLogin"
          @click="submit"
        >
          登录
        </el-button>
      </el-form>

      <div v-if="!needLogin" class="hint" style="margin-top: 12px; text-align: center">
        当前未启用登录（config.toml 的 [Auth] 未配置用户名密码）
      </div>
    </el-card>
  </div>
</template>

<style scoped>
.login-wrap {
  height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  background: #f0f2f5;
}

.login-card {
  width: 360px;
  padding: 8px 12px 20px;
}

.brand {
  text-align: center;
  margin: 12px 0 24px;
}

.brand-name {
  font-size: 26px;
  font-weight: 700;
  letter-spacing: 3px;
  color: #304156;
}

.brand-sub {
  margin-top: 6px;
  font-size: 13px;
  color: #909399;
}
</style>
