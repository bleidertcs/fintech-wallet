import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

const rewriteApi = (path) => path.replace(/^\/api/, '')

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      '/api/auth': {
        target: 'http://localhost:3001',
        changeOrigin: true,
        rewrite: rewriteApi,
      },
      '/api/users': {
        target: 'http://localhost:3002',
        changeOrigin: true,
        rewrite: rewriteApi,
      },
      '/api/transactions': {
        target: 'http://localhost:3003',
        changeOrigin: true,
        rewrite: rewriteApi,
      },
      '/api/notifications': {
        target: 'http://localhost:3004',
        changeOrigin: true,
        rewrite: rewriteApi,
      },
      '/api/worker': {
        target: 'http://localhost:3005',
        changeOrigin: true,
        rewrite: rewriteApi,
      },
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
        rewrite: rewriteApi,
      },
    },
  },
  build: {
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return undefined
          if (id.includes('recharts')) return 'vendor-charts'
          if (id.includes('jspdf')) return 'vendor-pdf'
          if (id.includes('xlsx')) return 'vendor-xlsx'
          if (id.includes('html5-qrcode') || id.includes('qrcode.react')) return 'vendor-qr'
          if (id.includes('@opentelemetry')) return 'vendor-otel'
          return undefined
        },
      },
    },
  },
})
