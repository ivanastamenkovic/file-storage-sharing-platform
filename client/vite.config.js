import { readFileSync } from 'node:fs'
import { Agent } from 'node:https'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

const gateway = process.env.GATEWAY_URL || 'https://localhost:8080'

const readCert = (name) => readFileSync(new URL(`../certs/${name}`, import.meta.url))

export default defineConfig(({ command }) => ({
  plugins: [react()],
  server: command === 'serve' ? {
    https: {
      cert: readCert('localhost.pem'),
      key: readCert('localhost-key.pem'),
    },
    proxy: {
      '/api': {
        target: gateway,
        changeOrigin: true,
        agent: new Agent({ ca: readCert('rootCA.pem') }),
      },
    },
  } : undefined,
}))