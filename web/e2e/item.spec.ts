import { accessible, expect, noSidewaysScroll, seed, sizes, test } from './help'

const photo = 'e2e/sideways.jpg' // 2400x1600, to be shown turned: 1600x2400
const cards = (page: import('@playwright/test').Page) => page.getByRole('list', { name: 'Clothes' }).getByRole('listitem')

for (const [size, viewport] of Object.entries(sizes)) {
  test.describe(size, () => {
    test.use({ viewport })

    test('adding by hand takes four taps', async ({ page }) => {
      await page.goto('/wardrobe')
      await page.getByRole('navigation').getByRole('link', { name: 'Add clothes' }).click()
      await page.getByText('Shirt', { exact: true }).click()
      await page.getByText('Navy', { exact: true }).click()
      await page.getByRole('button', { name: 'Save' }).click()
      await expect(cards(page)).toHaveCount(1)
      await expect(cards(page)).toContainText('Navy shirt')
      await expect(page.getByRole('status').filter({ hasText: 'Added Navy shirt' })).toBeVisible()
    })

    test('the form is accessible and fits', async ({ page }) => {
      await page.goto('/items/new')
      await expect(page.getByRole('heading', { name: 'Add clothes' })).toBeVisible()
      await page.getByText('More details').click()
      await accessible(page)
      await noSidewaysScroll(page)
      await page.screenshot({ path: `test-results/add-${size}.png`, fullPage: true })
    })
  })
}

test('a photo is previewed, turned upright and shown in the grid', async ({ page, request }) => {
  await page.goto('/items/new')
  await page.getByLabel('Photo').setInputFiles(photo)
  await expect(page.getByAltText('The photo you chose')).toBeVisible()
  await page.getByText('Coat', { exact: true }).click()
  await page.getByText('Navy', { exact: true }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  const img = cards(page).locator('img')
  await expect(img).toBeVisible()
  await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.naturalWidth / i.naturalHeight)).toBeCloseTo(2 / 3, 1)
  const { items } = await (await request.get('/api/v1/items')).json()
  const stored = await (await request.get(`/api/v1/photos/${items[0].photo_id}`)).body()
  expect(stored.length).toBeLessThanOrEqual(500_000)
  expect(stored.includes('GPS') || stored.includes('Exif')).toBe(false)
})

test('the type fills in season and formality, but not over your own choice', async ({ page }) => {
  await page.goto('/items/new')
  const winter = page.getByRole('checkbox', { name: 'Winter' })
  const formality = (n: string) => page.getByRole('radio', { name: n })
  await page.getByText('Coat', { exact: true }).click()
  await page.getByText('More details').click()
  await expect(winter).toBeChecked()
  await expect(formality('Smart to formal')).toBeChecked()
  await page.getByRole('checkbox', { name: 'Spring' }).check()
  await page.getByText('T-shirt', { exact: true }).click()
  await expect(winter).toBeChecked() // chosen by hand now, so it stays
  await expect(page.getByRole('checkbox', { name: 'Summer' })).not.toBeChecked()
  await expect(formality('Very casual')).toBeChecked() // not touched, so it follows
})

test('tapping Save twice makes one item', async ({ page, request }) => {
  await page.route('**/api/v1/items', async (r) => {
    await new Promise((ok) => setTimeout(ok, 300)) // a slow phone
    await r.continue()
  })
  await page.goto('/items/new')
  await page.getByText('Hat', { exact: true }).click()
  await page.getByText('Red', { exact: true }).click()
  await page.getByRole('button', { name: 'Save' }).evaluate((b: HTMLButtonElement) => { b.click(); b.click(); b.form?.requestSubmit() })
  await expect(cards(page)).toHaveCount(1)
  expect((await (await request.get('/api/v1/items')).json()).items).toHaveLength(1)
})

test('when only the photo fails, the item is kept and the photo can be sent again', async ({ page, request }) => {
  let broken = true
  await page.route('**/photos?kind=garment', (r) => (broken ? r.abort() : r.continue()))
  await page.goto('/items/new')
  await page.getByLabel('Photo').setInputFiles(photo)
  await page.getByText('Coat', { exact: true }).click()
  await page.getByText('Grey', { exact: true }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('alert').filter({ hasText: 'Saved, but the photo did not upload' })).toBeVisible()
  await expect(page).toHaveURL(/\/items\/\d+$/)
  broken = false
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(cards(page).locator('img')).toBeVisible()
  expect((await (await request.get('/api/v1/items')).json()).items).toHaveLength(1)
})

test('mistakes are named beside their field', async ({ page }) => {
  await page.goto('/items/new')
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Choose what it is.')).toBeVisible()
  await expect(page.getByText('Choose a main colour.')).toBeVisible()
  expect(await page.evaluate(() => (document.activeElement as HTMLInputElement).name)).toBe('type')
  await accessible(page)
  await page.getByText('Shirt', { exact: true }).click()
  await expect(page.getByText('Choose what it is.')).toBeHidden()
})

test('the first colour tapped is the main one, and three is the most', async ({ page, request }) => {
  await page.goto('/items/new')
  await page.getByText('Shirt', { exact: true }).click()
  for (const c of ['White', 'Blue', 'Red']) await page.getByText(c, { exact: true }).click()
  await expect(page.getByRole('checkbox', { name: 'Pink' })).toBeDisabled()
  await expect(page.getByText('Main colour: White')).toBeVisible()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(cards(page)).toHaveCount(1)
  expect((await (await request.get('/api/v1/items')).json()).items[0].colours).toEqual(['white', 'blue', 'red'])
})

test('editing keeps what it does not show and returns to the same filters', async ({ page, request }) => {
  const [id] = await seed(request, { type: 'coat', colours: ['navy'], name: 'Overcoat' }, { type: 'hat', colours: ['red'] })
  await page.goto('/wardrobe?colour=navy')
  await cards(page).getByRole('link').click()
  await expect(page.getByRole('heading', { name: 'Overcoat' })).toBeVisible()
  await expect(page.getByRole('radio', { name: 'Coat', exact: true })).toBeChecked()
  await page.getByLabel('Name').fill('Wool overcoat')
  await page.getByRole('checkbox', { name: 'Favourite' }).check()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page).toHaveURL(/colour=navy/)
  await expect(cards(page)).toContainText('Wool overcoat')
  expect(await (await request.get(`/api/v1/items/${id}`)).json()).toMatchObject({ favourite: true, seasons: ['autumn', 'winter'], formality: 4 })
})

test('retire hides an item and can be undone; delete asks first', async ({ page, request }) => {
  const [id] = await seed(request, { type: 'hat', colours: ['red'], name: 'Red beanie' })
  await page.goto(`/items/${id}`)
  await page.getByRole('button', { name: 'Retire' }).click()
  await expect(page.getByRole('heading', { name: 'Nothing here yet' })).toBeVisible()
  await page.goto(`/items/${id}`)
  await page.getByRole('button', { name: 'Bring back' }).click()
  await expect(cards(page)).toHaveCount(1)

  await page.goto(`/items/${id}`)
  await page.getByRole('button', { name: 'Delete' }).click()
  const ask = page.getByRole('dialog', { name: 'Delete Red beanie?' })
  await expect(ask).toBeVisible()
  await accessible(page)
  await ask.getByRole('button', { name: 'Keep it' }).click()
  await expect(ask).toBeHidden()
  expect((await request.get(`/api/v1/items/${id}`)).status()).toBe(200)
  await page.getByRole('button', { name: 'Delete' }).click()
  await ask.getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByRole('heading', { name: 'Nothing here yet' })).toBeVisible()
  expect((await request.get(`/api/v1/items/${id}`)).status()).toBe(404)
})

test('an item that is gone says so', async ({ page }) => {
  await page.goto('/items/99999')
  await expect(page.getByRole('alert')).toContainText('That item is not here any more.')
})

/** Saves a new item whose photo is held until let() is called. */
async function saveWithSlowPhoto(page: import('@playwright/test').Page, end: 'continue' | 'abort') {
  let let_ = () => {}
  const held = new Promise<void>((ok) => (let_ = ok))
  let sent = 0
  await page.route('**/photos?kind=garment', async (r) => {
    sent++
    await held
    await (end === 'abort' ? r.abort() : r.continue())
  })
  await page.goto('/wardrobe')
  await page.getByRole('navigation').getByRole('link', { name: 'Add clothes' }).click()
  await page.getByLabel('Photo').setInputFiles(photo)
  await expect(page.getByAltText('The photo you chose')).toBeVisible()
  await page.getByText('Coat', { exact: true }).click()
  await page.getByText('Navy', { exact: true }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect.poll(() => sent).toBe(1)
  return { finish: () => let_(), sent: () => sent }
}

for (const end of ['continue', 'abort'] as const) {
  test(`a save that ends (${end}) after you left does not disturb the next form`, async ({ page }) => {
    const upload = await saveWithSlowPhoto(page, end)
    const nav = page.getByRole('navigation')
    await nav.getByRole('link', { name: 'Wardrobe' }).click()
    await nav.getByRole('link', { name: 'Add clothes' }).click()
    await expect(page.getByRole('heading', { name: 'Add clothes' })).toBeVisible()
    await page.getByLabel('Name').fill('Half typed')
    upload.finish()
    const say = end === 'abort' ? 'Saved Navy coat, but its photo did not upload' : 'Added Navy coat'
    await expect(page.getByRole('status').filter({ hasText: say })).toBeVisible()
    await expect(page).toHaveURL(/\/items\/new$/)
    await expect(page.getByLabel('Name')).toHaveValue('Half typed')
  })
}

test('a photo chosen while another is being sent is sent too', async ({ page, request }) => {
  const upload = await saveWithSlowPhoto(page, 'continue')
  const before = await page.getByAltText('The photo you chose').getAttribute('src')
  await page.getByLabel('Photo').setInputFiles({ name: 'b.jpg', mimeType: 'image/jpeg', buffer: Buffer.from(await tinyJPEG(page), 'base64') })
  await expect(page.getByAltText('The photo you chose')).not.toHaveAttribute('src', before ?? '')
  upload.finish()
  await expect(cards(page)).toHaveCount(1)
  expect(upload.sent()).toBe(2)
  const { items } = await (await request.get('/api/v1/items')).json()
  const size = await page.evaluate(async (id) => (await createImageBitmap(await (await fetch(`/api/v1/photos/${id}`)).blob())).width, items[0].photo_id)
  expect(size).toBe(40)
})

const tinyJPEG = (page: import('@playwright/test').Page) =>
  page.evaluate(() => {
    const c = document.createElement('canvas')
    c.width = c.height = 40
    return c.toDataURL('image/jpeg').split(',')[1] ?? ''
  })
