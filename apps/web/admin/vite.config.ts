import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      '/v1': 'http://localhost:8080',
    },
  },
  build: {
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes('node_modules')) {
            if (id.includes('chart.js')) return 'chart'
            if (id.includes('reka-ui')) return 'reka'
            if (id.includes('vue')) return 'vue'
            return 'vendor'
          }
          if (id.includes('/packages/ui-kit/')) return 'ui-kit'
        },
      },
    },
  },
})
