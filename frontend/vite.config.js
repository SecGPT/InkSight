import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// 开发模式：vite 开发服务器（热更新），直连后端 API（后端已开 CORS）
// 生产模式：npm run build 产出 build/web/，由 Go 静态服务（inksight-web）托管
export default defineConfig({
  plugins: [vue()],
  server: {
    port: 8007,
    host: true,
  },
  build: {
    outDir: '../build/web',
    emptyOutDir: true,
    chunkSizeWarningLimit: 1024,
  },
})
