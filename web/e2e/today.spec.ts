import type { APIRequestContext, Page } from '@playwright/test'
import { accessible, expect, noSidewaysScroll, seed, sizes, test, type NewItem } from './help'

const casual: NewItem[] = [
  { type: 'tshirt', colours: ['white'], name: 'White tee', seasons: [] },
  { type: 'polo', colours: ['navy'], name: 'Navy polo', seasons: [] },
  { type: 'jeans', colours: ['navy'], name: 'Dark jeans' },
  { type: 'jeans', colours: ['grey'], name: 'Grey jeans' },
  { type: 'sneakers', colours: ['white'], name: 'White sneakers' },
]
const smart: NewItem[] = [
  { type: 'shirt', colours: ['blue'], name: 'Blue shirt' },
  { type: 'trousers', colours: ['grey'], name: 'Grey trousers' },
  { type: 'loafers', colours: ['brown'], name: 'Brown loafers' },
]
const cards = (page: Page) => page.getByRole('list', { name: 'Outfits' }).locator(':scope > li')
const wears = async (request: APIRequestContext) => (await (await request.get('/api/v1/wears')).json()).wears.length

for (const [size, viewport] of Object.entries(sizes)) {
  test.describe(size, () => {
    test.use({ viewport })

    test('shows outfits with reasons, and pickers change them in place', async ({ page, request }) => {
      await seed(request, ...casual, ...smart)
      await page.goto('/')
      await expect(page.getByRole('heading', { level: 1 })).toHaveText('What to wear today')
      await expect(page.getByRole('radio', { name: 'Everyday' })).toBeChecked()
      await expect(page.getByRole('radio', { name: 'Casual' })).toBeChecked()
      await expect(page.getByLabel('Time')).toHaveValue(/morning|day|evening/)
      await expect(page.getByLabel('Season')).toHaveValue(/spring|summer|autumn|winter/)
      await expect(cards(page)).toHaveCount(2)
      for (const c of await cards(page).all()) await expect(c.getByRole('list', { name: 'Why' }).getByRole('listitem').first()).not.toBeEmpty()
      await accessible(page)
      await noSidewaysScroll(page)
      await page.screenshot({ path: `test-results/today-${size}.png`, fullPage: true })

      await page.evaluate(() => Object.assign(window, { same: true }))
      await page.getByRole('radio', { name: 'Work' }).check()
      await page.getByRole('radio', { name: 'Smart' }).check()
      await expect(cards(page).first()).toContainText('Blue shirt')
      expect(await page.evaluate(() => 'same' in window)).toBe(true)

      await page.reload()
      await expect(page.getByRole('radio', { name: 'Work' })).toBeChecked()
      await expect(page.getByRole('radio', { name: 'Smart' })).toBeChecked()
    })

    test('an empty wardrobe offers to add clothes', async ({ page }) => {
      await page.goto('/')
      await expect(page.getByRole('main').getByRole('link', { name: 'Add clothes' })).toHaveAttribute('href', '/items/new')
      await accessible(page)
    })
  })
}

test('wearing one is recorded once and stays after a reload', async ({ page, request }) => {
  await seed(request, ...casual)
  await page.goto('/')
  const first = cards(page).first()
  const names = await first.getByRole('list', { name: 'Pieces' }).innerText()
  await first.getByRole('button', { name: 'Wear this' }).dblclick()
  await expect(first.getByRole('button', { name: 'Worn today' })).toBeVisible()
  await first.getByRole('button', { name: 'Worn today' }).click({ force: true })
  await page.waitForTimeout(300)
  expect(await wears(request)).toBe(1)
  await page.reload()
  await expect(cards(page).first().getByRole('button', { name: 'Worn today' })).toBeVisible()
  expect(await cards(page).first().getByRole('list', { name: 'Pieces' }).innerText()).toBe(names)
})

test('saving one puts it on the Outfits screen', async ({ page, request }) => {
  await seed(request, ...casual)
  await page.goto('/')
  await cards(page).first().getByRole('button', { name: 'Save' }).dblclick()
  await expect(cards(page).first().getByRole('button', { name: 'Saved' })).toBeVisible()
  await page.getByRole('link', { name: 'Outfits' }).click()
  await expect(page.getByRole('list', { name: 'Outfits' }).locator(':scope > li')).toHaveCount(1)
})

test('it goes to the canvas with its pieces', async ({ page, request }) => {
  await seed(request, ...casual)
  await page.goto('/')
  await expect(cards(page).first().getByRole('link', { name: 'Open on canvas' })).toHaveAttribute('href', /^\/canvas\?items=\d+,\d+,\d+&source=suggested$/)
})

test('a missing piece is named', async ({ page, request }) => {
  await seed(request, ...smart, { type: 'dress_shirt', colours: ['white'], name: 'Dress shirt' })
  await page.goto('/')
  await page.getByRole('radio', { name: 'Work' }).check()
  await page.getByRole('radio', { name: 'Formal' }).check()
  await expect(page.getByText('No formal shoes yet, so these are smart')).toBeVisible()
  await expect(cards(page)).toHaveCount(1)
})

test('a slow answer to an old choice never replaces a newer one', async ({ page, request }) => {
  await seed(request, ...casual, ...smart)
  await page.goto('/')
  await page.getByRole('radio', { name: 'Work' }).check()
  await expect(cards(page).first()).toBeVisible()
  await page.route('**/api/v1/suggestions*style=smart*', async (r) => {
    await new Promise((done) => setTimeout(done, 1200))
    await r.continue().catch(() => undefined)
  })
  const late = page.waitForResponse('**/suggestions*style=smart*')
  await page.getByRole('radio', { name: 'Smart' }).check()
  await page.getByRole('radio', { name: 'Casual' }).check()
  await late
  await page.waitForTimeout(300)
  await expect(cards(page).first()).toContainText('jeans')
  await expect(page.getByRole('radio', { name: 'Casual' })).toBeChecked()
})

test('a failed answer says so, and the next choice clears it', async ({ page, request }) => {
  await seed(request, ...casual)
  await page.goto('/')
  await expect(cards(page).first()).toBeVisible()
  await page.route('**/api/v1/suggestions*', (r) => r.abort(), { times: 1 })
  await page.getByRole('radio', { name: 'Home' }).check()
  await expect(page.getByRole('alert')).toContainText('cannot be reached')
  await page.getByRole('radio', { name: 'Everyday' }).check()
  await expect(page.getByRole('alert')).toBeHidden()
})

test('clothes for another season are not called missing', async ({ page, request }) => {
  await seed(request, { type: 'tshirt', colours: ['white'], seasons: ['summer'] }, { type: 'jeans', colours: ['navy'] }, { type: 'sneakers', colours: ['white'] })
  await page.goto('/')
  await page.getByLabel('Season').selectOption('winter')
  await expect(page.getByText('No casual top for winter')).toBeVisible()
  await page.getByRole('link', { name: 'See your casual tops' }).click()
  await expect(page.getByRole('list', { name: 'Clothes' }).getByRole('listitem')).toHaveCount(1)
})

test('a saved suggestion says so', async ({ page, request }) => {
  const ids = await seed(request, casual[0]!, casual[2]!, casual[4]!)
  await request.post('/api/v1/outfits', { data: { source: 'picked', pieces: ids.map((item_id) => ({ item_id })) } })
  await page.goto('/')
  await expect(cards(page).getByRole('button', { name: 'Saved' })).toBeVisible()
})

test('coming back the next morning asks again', async ({ page, request }) => {
  await seed(request, ...casual)
  await page.clock.install({ time: new Date('2026-12-23T20:00:00') })
  await page.goto('/')
  await cards(page).first().getByRole('button', { name: 'Wear this' }).click()
  await expect(cards(page).first().getByRole('button', { name: 'Worn today' })).toBeVisible()
  const back = () => page.evaluate(() => { document.dispatchEvent(new Event('visibilitychange')) })
  let asked = 0
  await page.route('**/api/v1/suggestions*', async (r) => {
    asked++
    const json = await (await r.fetch()).json()
    for (const o of json.outfits) o.worn_today = false
    await r.fulfill({ json: { ...json, asked: { ...json.asked, time: 'morning', season: 'spring' } } })
  })
  await back() // moments later: nothing to ask
  await page.clock.setFixedTime(new Date('2026-12-24T07:00:00'))
  await back()
  await expect(cards(page).first().getByRole('button', { name: 'Wear this' })).toBeVisible()
  await expect(page.getByLabel('Time')).toHaveValue('morning')
  await expect(page.getByLabel('Season')).toHaveValue('spring')
  expect(asked).toBe(1)
})
