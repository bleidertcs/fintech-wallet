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
        manualChunks: {
          'vendor-charts': ['recharts'],
          'vendor-pdf': ['jspdf', 'jspdf-autotable'],
          'vendor-xlsx': ['xlsx'],
          'vendor-qr': ['html5-qrcode', 'qrcode.react'],
          'vendor-otel': [
            '@opentelemetry/api',
            '@opentelemetry/sdk-trace-web',
            '@opentelemetry/sdk-trace-base',
            '@opentelemetry/exporter-trace-otlp-http',
          ],
        },
      },
    },
  },
})
