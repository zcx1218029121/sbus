<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'

const route = useRoute()

// 侧边栏高亮：编辑页归属于"物模型"
const activeMenu = computed(() => {
  if (route.path.startsWith('/models')) return '/models'
  if (route.path === '/live') return '/live'
  if (route.path.startsWith('/channels')) return '/channels'
  return route.path
})
</script>

<template>
  <el-container style="height: 100%">
    <el-aside width="200px" style="background: #304156">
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
        <el-menu-item index="/jobs">任务</el-menu-item>
      </el-menu>
    </el-aside>

    <el-container>
      <el-main style="padding: 0; overflow-y: auto">
        <router-view />
      </el-main>
    </el-container>
  </el-container>
</template>

<style scoped>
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
