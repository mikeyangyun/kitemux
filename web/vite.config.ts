import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

const localServer = {
  host: '127.0.0.1',
  strictPort: true,
  proxy: { '/api': { target: 'http://127.0.0.1:8787', ws: true } },
  headers: { 'X-Frame-Options': 'DENY' },
}

export default defineConfig({
  plugins: [react()],
  server: { ...localServer, port: 5173 },
  preview: { ...localServer, port: 4173 },
})
