import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  // While developing, Vite serves the pages and passes API calls to the Go server.
  server: { proxy: { '/api': 'http://127.0.0.1:8080' } },
  // The security policy refuses files written into the style sheet, such as small fonts.
  build: { assetsInlineLimit: 0 },
  test: { environment: 'jsdom' },
})
