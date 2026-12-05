import { fileURLToPath, URL } from 'node:url'

import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// Backend Go berjalan di :8081 (HTTP_ADDR di .env.example root). Port 8080 sering dipakai
// layanan lain di laptop developer. Ganti target dengan env HRIS_API_ORIGIN bila perlu.
// Proxy tidak mengubah header Host (changeOrigin: false) agar backend tetap bisa membaca
// subdomain tenant, mis. nusantara.localhost:5173 (docs/02-architecture.md, bagian Multi-tenant).
const apiTarget = process.env.HRIS_API_ORIGIN ?? 'http://localhost:8081'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    port: 5173,
    strictPort: true,
    allowedHosts: ['.localhost'],
    proxy: {
      '/api': { target: apiTarget, changeOrigin: false },
      '/healthz': { target: apiTarget, changeOrigin: false },
    },
  },
})
