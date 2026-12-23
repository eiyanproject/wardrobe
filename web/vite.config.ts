import { defineConfig } from 'vitest/config'

export default defineConfig({
  build: { outDir: '../internal/web/dist', emptyOutDir: true, target: 'es2022' },
  server: { proxy: { '/api': 'http://localhost:8080' } },
  test: { include: ['src/**/*.test.ts'] },
})
