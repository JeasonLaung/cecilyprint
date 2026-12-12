import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// 后台 admin 前端配置
// dev: vite 5900，代理 /api 到当前后端端口；build: 产物输出到 dist/，供 gin 静态服务
const backendTarget = `http://127.0.0.1:${process.env.APP_PORT || '8070'}`
export default defineConfig({
    plugins: [react()],
    cacheDir: ".vite",
    server: {
      host: '127.0.0.1',
      port: 5900,
      allowedHosts: ['localhost'],
      proxy: {
        '/api': {
          target: backendTarget,
          changeOrigin: true,
        },
        '/static/files': {
          target: backendTarget,
          changeOrigin: true,
        },
        '/health': {
          target: backendTarget,
          changeOrigin: true,
        },
      },
    },
    build: {
      outDir: 'dist',
      sourcemap: false,
    },
})
