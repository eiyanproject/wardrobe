import AxeBuilder from '@axe-core/playwright'
import { expect, test as base, type APIRequestContext, type Page } from '@playwright/test'

export { expect }
export const sizes = { phone: { width: 360, height: 800 }, desktop: { width: 1280, height: 800 } }

export type NewItem = { type: string; colours: string[]; name?: string; seasons?: string[]; pattern?: string; favourite?: boolean }

/** Every test starts with an empty wardrobe and fails on any script error. */
export const test = base.extend<{ clean: void }>({
  clean: [
    async ({ request, page }, use) => {
      for (const q of ['', '?retired=1']) {
        const { items } = await (await request.get(`/api/v1/items${q}`)).json()
        for (const i of items) await request.delete(`/api/v1/items/${i.id}`)
      }
      const { photos } = await (await request.get('/api/v1/photos')).json()
      for (const p of photos) await request.delete(`/api/v1/photos/${p.id}`)
      await tagger(request, {})
      // Page timings stay here: a whole run would use up the server's limit of reports a minute.
      await page.route('**/api/v1/telemetry', (r) => r.fulfill({ status: 204 }))
      const errors: string[] = []
      page.on('pageerror', (e) => errors.push(String(e)))
      page.on('console', (m) => {
        if (m.type() === 'error' && /Content Security Policy/.test(m.text())) errors.push(m.text())
      })
      await use()
      expect(errors).toEqual([])
    },
    { auto: true },
  ],
})

/** What the fake tagger answers from now on; {} is a photo that says nothing. */
export async function tagger(request: APIRequestContext, answer: { status?: number; delay?: number; body?: unknown; cutout?: boolean }) {
  expect((await request.put('http://127.0.0.1:8098/', { data: answer })).ok()).toBe(true)
}

export async function seed(request: APIRequestContext, ...items: NewItem[]): Promise<number[]> {
  const ids: number[] = []
  for (const data of items) {
    const r = await request.post('/api/v1/items', { data })
    expect(r.status()).toBe(201)
    ids.push((await r.json()).id)
  }
  return ids
}

export const six: NewItem[] = [
  { type: 'shirt', colours: ['white'], name: 'Oxford shirt' },
  { type: 'sweater', colours: ['navy'], name: 'Lambswool sweater' },
  { type: 'tshirt', colours: ['navy'], name: 'Pocket tee' },
  { type: 'coat', colours: ['navy', 'grey'], name: 'Wool overcoat', favourite: true },
  { type: 'shorts', colours: ['beige'], name: 'Linen shorts' },
  { type: 'shirt', colours: ['blue', 'white'], name: 'Breton shirt', pattern: 'striped' },
]

export async function accessible(page: Page) {
  const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze()
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(' ')}`)).toEqual([])
}

export async function noSidewaysScroll(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
}
