import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// 前端与后端**同源**：
//   - 开发期：vite dev server 把 /api 代理到本地 sbus
//   - 生产期：dist 由 Go 通过 go:embed 托管在同一个端口
// 这样不需要 CORS，也不多一个部署面（现场是内网/离线环境）。
export default defineConfig({
  plugins: [vue()],
  base: '/',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    sourcemap: false,
  },
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:9999',
        changeOrigin: true,
      },
    },
  },
})
