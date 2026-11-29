<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { api, checkSession, resetSessionCache } from './api'

const route = useRoute()
const router = useRouter()

const isLogin = computed(() => route.path === '/login')
const user = ref('')
const authEnabled = ref(false)

async function refreshUser() {
  const s = await checkSession()
  authEnabled.value = s.authEnabled !== false
  user.value = s.user || ''
}

async function doLogout() {
  try {
    await api.logout()
  } catch {
    // 忽略：即使失败也要回登录页
  }
  resetSessionCache()
  user.value = ''
  ElMessage.success('已退出')
  router.replace('/login')
}

onMounted(refreshUser)

// 登录成功后是前端路由跳转，App 不会重新挂载，需要跟着路由刷新登录态
watch(
  () => route.path,
  (p) => {
    if (p !== '/login') refreshUser()
  },
)

// 侧边栏高亮：编辑页归属于"物模型"
const activeMenu = computed(() => {
  if (route.path.startsWith('/models')) return '/models'
  if (route.path === '/live') return '/live'
  if (route.path.startsWith('/channels')) return '/channels'
  return route.path
})
</script>

<template>
  <router-view v-if="isLogin" />

  <el-container v-else style="height: 100%">
    <el-aside width="200px" style="background: #304156; position: relative">
      <div class="brand">
        <span class="brand-name">SBUS</span>
        <span class="brand-sub">设备总线控制台</span>
      </div>

      <el-menu
        :default-active="activeMenu"
        router
        background-color="#304156"
        text-color="#bfcbd9"
        active-text-color="#409eff"
        style="border-right: none"
      >
        <el-menu-item index="/models">物模型</el-menu-item>
        <el-menu-item index="/live">实时值</el-menu-item>
        <el-menu-item index="/channels">通道</el-menu-item>
        <el-menu-item index="/bus">协同</el-menu-item>
        <el-menu-item index="/north">北向</el-menu-item>
        <el-menu-item index="/jobs">任务</el-menu-item>
      </el-menu>

      <div v-if="authEnabled" class="user-box">
        <span class="user-name">{{ user || '未登录' }}</span>
        <el-button link type="primary" size="small" @click="doLogout">退出</el-button>
      </div>
    </el-aside>

    <el-container>
      <el-main style="padding: 0; overflow-y: auto">
        <router-view />
      </el-main>
    </el-container>
  </el-container>
</template>

<style scoped>
.user-box {
  position: absolute;
  bottom: 0;
  left: 0;
  right: 0;
  height: 48px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 16px;
  border-top: 1px solid rgba(255, 255, 255, 0.08);
  color: #bfcbd9;
  font-size: 13px;
}

.user-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.brand {
  height: 56px;
  display: flex;
  flex-direction: column;
  justify-content: center;
  padding: 0 20px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
}

.brand-name {
  color: #fff;
  font-size: 17px;
  font-weight: 600;
  letter-spacing: 1px;
}

.brand-sub {
  color: #8795a8;
  font-size: 11px;
  margin-top: 2px;
}
</style>
