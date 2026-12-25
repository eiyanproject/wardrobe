import { defineConfig, devices } from '@playwright/test'

// The tests run against the real program with an empty data folder.
const data = `/tmp/wardrobe-e2e-${Date.now()}`

export default defineConfig({
  testDir: 'e2e',
  workers: 1, // one database
  retries: 0,
  timeout: 40_000, // the first page is slow on a busy computer
  expect: { timeout: 4_000 },
  reporter: 'list',
  use: { baseURL: 'http://127.0.0.1:8099', trace: 'retain-on-failure' },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: [
    { command: 'node e2e/fake-tagger.mjs', url: 'http://127.0.0.1:8098/healthz' },
    {
    command: process.env.WARDROBE_BIN ?? 'go run ../cmd/wardrobe',
    url: 'http://127.0.0.1:8099/readyz',
    env: { WARDROBE_ADDR: ':8099', WARDROBE_DATA_DIR: data, TAGGER_URL: 'http://127.0.0.1:8098', TZ: 'Asia/Tokyo' },
    timeout: 120_000,
    },
  ],
})
