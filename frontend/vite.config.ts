import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  server: {
    host: true,
    proxy: {
      // Backend from docker compose (BACKEND_PORT, default 8090)
      '/api': process.env.API_URL ?? 'http://127.0.0.1:8090',
    },
  },
})
