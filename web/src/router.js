import { createRouter, createWebHistory } from 'vue-router'

import { checkSession } from './api'

import Models from './views/Models.vue'
import ModelEdit from './views/ModelEdit.vue'
import Channels from './views/Channels.vue'
import Live from './views/Live.vue'
import Bus from './views/Bus.vue'
import North from './views/North.vue'
import Jobs from './views/Jobs.vue'
import Login from './views/Login.vue'

const routes = [
  { path: '/', redirect: '/models' },
  { path: '/models', name: 'models', component: Models, meta: { title: '物模型' } },
  { path: '/models/new', name: 'model-new', component: ModelEdit, meta: { title: '新建物模型' } },
  { path: '/models/:id', name: 'model-edit', component: ModelEdit, meta: { title: '编辑物模型' } },
  { path: '/live', name: 'live', component: Live, meta: { title: '实时值' } },
  { path: '/channels', name: 'channels', component: Channels, meta: { title: '通道' } },
  { path: '/bus', name: 'bus', component: Bus, meta: { title: '协同' } },
  { path: '/north', name: 'north', component: North, meta: { title: '北向' } },
  { path: '/jobs', name: 'jobs', component: Jobs, meta: { title: '任务' } },
  { path: '/login', name: 'login', component: Login, meta: { title: '登录', public: true } },
  { path: '/:pathMatch(.*)*', redirect: '/models' },
]

// 使用 history 模式：服务端已配置 SPA fallback（NoRoute -> index.html）
const router = createRouter({ history: createWebHistory(), routes })

// 未登录则跳登录页；回跳地址带上原路径
router.beforeEach(async (to) => {
  if (to.meta.public) return true

  const s = await checkSession()
  if (s.authEnabled === false) return true
  if (!s.authed) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  return true
})

export default router
