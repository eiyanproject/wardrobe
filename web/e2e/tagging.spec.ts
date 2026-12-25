import type { Page } from '@playwright/test'
import { accessible, expect, noSidewaysScroll, sizes, seed, tagger, test } from './help'

const guesses = (...ids: [string, number][]) => ids.map(([id, confidence]) => ({ id, confidence }))
const shirt = { types: guesses(['shirt', 0.9], ['polo', 0.06], ['dress_shirt', 0.02]), pattern: { id: 'checked', confidence: 0.95 } }
const loafers = { types: guesses(['loafers', 0.97], ['dress_shoes', 0.02], ['boots', 0.01]), pattern: { id: 'plain', confidence: 0.9 } }

const cards = (page: Page) => page.getByRole('list', { name: 'Clothes' }).getByRole('listitem')
const type = (page: Page, name: string) => page.getByRole('radio', { name, exact: true })
const guess = (page: Page, name: string) => page.getByRole('button', { name: `${name}?`, exact: true })

/** A navy square on white. */
async function choose(page: Page, label = 'Photo') {
  const b64 = await page.evaluate(() => {
    const c = document.createElement('canvas')
    c.width = 300
    c.height = 400
    const p = c.getContext('2d')!
    p.fillStyle = '#fff'
    p.fillRect(0, 0, 300, 400)
    p.fillStyle = '#1F2A4D'
    p.fillRect(40, 40, 220, 320)
    return c.toDataURL('image/jpeg').split(',')[1] ?? ''
  })
  await page.getByLabel(label).setInputFiles({ name: 'a.jpg', mimeType: 'image/jpeg', buffer: Buffer.from(b64, 'base64') })
}

/** Makes the page believe that the tagger is stopped. */
const stopped = (page: Page) =>
  page.route(/\/api\/v1\/(photos\?kind|tag-jobs)/, async (r) => {
    const res = await r.fetch()
    const body = await res.json()
    const off = { state: 'queued', tagger: 'degraded', result: undefined }
    await r.fulfill({ response: res, json: body.job ? { ...body, job: { ...body.job, ...off } } : { ...body, ...off } })
  })

for (const [size, viewport] of Object.entries(sizes)) {
  test.describe(size, () => {
    test.use({ viewport })
    test('a photo fills in the form, and Save keeps both', async ({ page, request }) => {
      await tagger(request, { body: shirt, delay: 1500 })
      await page.goto('/items/new')
      await choose(page)
      await expect(page.getByText('Looking at your photo\u2026')).toBeVisible()
      await page.getByLabel('Name').fill('Office shirt') // the form stays usable
      await expect(type(page, 'Shirt')).toBeChecked()
      await expect(page.getByRole('group', { name: 'What is it?' })).toContainText('Suggested', { useInnerText: true })
      await expect(guess(page, 'Polo shirt')).toBeVisible()
      await expect(guess(page, 'Dress shirt')).toBeVisible()
      await guess(page, 'Navy').click()
      await expect(page.getByRole('checkbox', { name: 'Navy' })).toBeChecked()
      await expect(page.getByText('Looks like')).toBeHidden() // no guesses left
      await page.getByText('More details').click()
      await expect(page.getByRole('radio', { name: 'Checked' })).toBeChecked()
      await expect(page.getByLabel('Name')).toHaveValue('Office shirt')
      await accessible(page)
      await noSidewaysScroll(page)
      await page.screenshot({ path: `test-results/tagged-${size}.png`, fullPage: true })
      await page.getByRole('button', { name: 'Save' }).click()
      await expect(cards(page).locator('img')).toBeVisible()
      const { items } = await (await request.get('/api/v1/items')).json()
      expect(items).toMatchObject([{ name: 'Office shirt', type: 'shirt', colours: ['navy'], pattern: 'checked' }])
      expect((await (await request.get('/api/v1/photos')).json()).photos).toEqual([]) // it belongs to the item now
    })
  })
}

test('another guess is one tap, and is no longer a suggestion', async ({ page, request }) => {
  await tagger(request, { body: shirt })
  await page.goto('/items/new')
  await choose(page)
  await guess(page, 'Dress shirt').click()
  await expect(type(page, 'Dress shirt')).toBeChecked()
  await expect(page.getByRole('group', { name: 'What is it?' })).not.toContainText('Suggested', { useInnerText: true })
  await page.getByText('More details').click()
  await expect(page.getByRole('radio', { name: 'Formal', exact: true })).toBeChecked() // follows the type
})

test('what you filled in is never overwritten', async ({ page, request }) => {
  await tagger(request, { body: shirt, delay: 1500 })
  await page.goto('/items/new')
  await choose(page)
  await page.getByText('Coat', { exact: true }).click()
  await page.getByText('Red', { exact: true }).click()
  await page.getByText('More details').click()
  await page.getByText('Plain', { exact: true }).click()
  await expect(page.getByText('Looking at your photo\u2026')).toBeVisible()
  await expect(page.getByText('Looking at your photo\u2026')).toBeHidden()
  await expect(type(page, 'Coat')).toBeChecked()
  await expect(page.getByText('Main colour: Red')).toBeVisible()
  await expect(page.getByRole('radio', { name: 'Plain' })).toBeChecked()
  await expect(guess(page, 'Shirt')).toHaveCount(0)
})

test('shoes are always asked about', async ({ page, request }) => {
  await tagger(request, { body: loafers })
  await page.goto('/items/new')
  await choose(page)
  await expect(page.getByText('Which shoes are these?')).toBeVisible()
  await expect(type(page, 'Loafers')).not.toBeChecked()
  await guess(page, 'Navy').click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.locator('#type-problem')).toHaveText('Which shoes are these?')
  await guess(page, 'Loafers').click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(cards(page)).toContainText('Navy loafers')
})

test('an unsure answer ticks nothing but offers its guesses', async ({ page, request }) => {
  await tagger(request, { body: { types: guesses(['shirt', 0.4], ['polo', 0.35], ['jacket', 0.2]), pattern: { id: 'dotted', confidence: 0.4 } } })
  await page.goto('/items/new')
  await choose(page)
  await expect(guess(page, 'Shirt')).toBeVisible()
  await expect(type(page, 'Shirt')).not.toBeChecked()
  await page.getByText('More details').click()
  await expect(page.getByRole('radio', { name: 'Plain' })).toBeChecked()
})

test('leaving early and coming back shows the photo and its suggestions', async ({ page, request }) => {
  await tagger(request, { body: shirt, delay: 1500 })
  await page.goto('/items/new')
  await choose(page)
  await expect(page.getByText('Looking at your photo\u2026')).toBeVisible()
  await page.getByRole('navigation').getByRole('link', { name: 'Wardrobe' }).click()
  await expect(page.getByRole('heading', { name: 'Nothing here yet' })).toBeVisible()
  await page.getByRole('navigation').getByRole('link', { name: 'Add clothes' }).click()
  await expect(page.getByAltText('The photo you chose')).toBeVisible()
  await expect(type(page, 'Shirt')).toBeChecked()
  await page.reload()
  await expect(type(page, 'Shirt')).toBeChecked()
  await page.getByRole('button', { name: 'Remove photo' }).click()
  await expect(page.getByAltText('The photo you chose')).toHaveCount(0)
  await expect.poll(async () => (await (await request.get('/api/v1/photos')).json()).photos.length).toBe(0)
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Add clothes' })).toBeVisible()
  await expect(page.getByAltText('The photo you chose')).toHaveCount(0)
})

test('without the tagger the form says so and works', async ({ page }) => {
  await stopped(page)
  await page.goto('/items/new')
  await choose(page)
  await expect(page.getByText('Automatic tags are off right now. You can fill this in by hand.')).toBeVisible()
  await page.getByText('Shirt', { exact: true }).click()
  await page.getByText('Navy', { exact: true }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(cards(page).locator('img')).toBeVisible()
})

test('a photo that could not be tagged can be tried again', async ({ page, request }) => {
  await tagger(request, { status: 422 })
  await page.goto('/items/new')
  await choose(page)
  await expect(page.getByText('Your photo could not be read automatically.')).toBeVisible()
  await tagger(request, { body: shirt })
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(type(page, 'Shirt')).toBeChecked()
})

test('a label fills in size and material only', async ({ page, request }) => {
  await tagger(request, { body: { pattern: { id: '', confidence: 0 }, text: 'ACME\nSIZE M\n100% WOOL', size: 'M', material: 'wool' } })
  await page.goto('/items/new')
  await page.getByText('More details').click()
  await page.getByLabel('Size').fill('L')
  await choose(page, 'Read the care label')
  await expect(page.getByLabel('Material')).toHaveValue('wool')
  await expect(page.getByLabel('Size')).toHaveValue('L') // typed by hand
  await expect(page.getByLabel('Brand')).toHaveValue('')
  await expect(page.getByLabel('Name')).toHaveValue('')
  await expect(page.getByText('ACME')).toBeVisible()
  await accessible(page)
  await page.getByText('Shirt', { exact: true }).click()
  await page.getByText('Navy', { exact: true }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(cards(page)).toHaveCount(1)
  expect((await (await request.get('/api/v1/photos')).json()).photos).toEqual([])
})

test('the label of a saved item can be read later', async ({ page, request }) => {
  await tagger(request, { body: { pattern: { id: '', confidence: 0 }, text: 'SIZE M', size: 'M' } })
  const [id] = await seed(request, { type: 'coat', colours: ['navy'], name: 'Overcoat' })
  await page.goto(`/items/${id}`)
  await choose(page, 'Read the care label')
  await expect(page.getByLabel('Size')).toHaveValue('M')
  expect((await (await request.get(`/api/v1/items/${id}`)).json()).size).toBe('') // until Save
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(cards(page)).toHaveCount(1)
  expect((await (await request.get(`/api/v1/items/${id}`)).json()).size).toBe('M')
})

test('a file that is no photo is refused at once', async ({ page }) => {
  await page.goto('/items/new')
  await page.getByLabel('Photo').setInputFiles({ name: 'a.jpg', mimeType: 'image/jpeg', buffer: Buffer.from('not a photo') })
  await expect(page.getByRole('alert').filter({ hasText: 'Use a JPEG, PNG or WebP.' })).toBeVisible()
  await expect(page.getByAltText('The photo you chose')).toHaveCount(0)
  await page.getByText('Shirt', { exact: true }).click()
  await page.getByText('Navy', { exact: true }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(cards(page)).toHaveCount(1)
})

test('changing the photo forgets the first one', async ({ page, request }) => {
  await tagger(request, { body: loafers, delay: 1200 })
  await page.goto('/items/new')
  await choose(page)
  await expect(page.getByText('Looking at your photo\u2026')).toBeVisible()
  await tagger(request, { body: shirt })
  await choose(page)
  await expect(type(page, 'Shirt')).toBeChecked()
  await page.waitForTimeout(1500) // the first answer would have come by now
  await expect(page.getByText('Which shoes are these?')).toHaveCount(0)
  expect((await (await request.get('/api/v1/photos')).json()).photos).toHaveLength(1)
})

test('what a photo suggested goes with it', async ({ page, request }) => {
  await tagger(request, { body: shirt })
  await page.goto('/items/new')
  await page.getByText('More details').click()
  await page.getByRole('checkbox', { name: 'Winter' }).check()
  await choose(page)
  await expect(type(page, 'Shirt')).toBeChecked()
  await tagger(request, { body: { types: guesses(['coat', 0.9]), pattern: { id: 'striped', confidence: 0.95 } } })
  await choose(page)
  await expect(type(page, 'Coat')).toBeChecked()
  await expect(page.getByRole('radio', { name: 'Striped' })).toBeChecked()
  await page.getByRole('button', { name: 'Remove photo' }).click()
  await expect(type(page, 'Coat')).not.toBeChecked()
  await expect(page.getByRole('radio', { name: 'Plain' })).toBeChecked()
  await expect(page.getByRole('checkbox', { name: 'Winter' })).toBeChecked() // chosen by hand
  await expect(page.getByRole('group', { name: 'What is it?' })).not.toContainText('Suggested', { useInnerText: true })
})

/** Holds uploads to path until the returned function is called. */
async function hold(page: Page, path: string) {
  let go = () => {}
  const held = new Promise<void>((ok) => (go = ok))
  await page.route(path, async (r) => {
    await held
    await r.continue()
  })
  return () => go()
}
const waitingPhotos = async (request: import('@playwright/test').APIRequestContext) => (await (await request.get('/api/v1/photos')).json()).photos
const label = { body: { pattern: { id: '', confidence: 0 }, text: 'SIZE M', size: 'M' } }

test('Save during the upload of a label keeps the label with its item', async ({ page, request }) => {
  await tagger(request, label)
  const go = await hold(page, '**/api/v1/photos?kind=label')
  await page.goto('/items/new')
  await page.getByText('More details').click()
  const sent = page.waitForRequest('**/api/v1/photos?kind=label')
  await choose(page, 'Read the care label')
  await sent
  await page.getByText('Shirt', { exact: true }).click()
  await page.getByText('Navy', { exact: true }).click()
  const saved = page.waitForResponse((r) => r.url().endsWith('/api/v1/items') && r.request().method() === 'POST')
  await page.getByRole('button', { name: 'Save' }).click()
  await saved
  go()
  await expect(cards(page)).toHaveCount(1)
  expect(await waitingPhotos(request)).toEqual([])
})

test('a label from an earlier visit says so and can be removed', async ({ page, request }) => {
  await tagger(request, label)
  await page.goto('/items/new')
  await page.getByText('More details').click()
  await choose(page, 'Read the care label')
  await expect(page.getByLabel('Size')).toHaveValue('M')
  await page.reload()
  await expect(page.getByLabel('Size')).toHaveValue('M')
  await expect(page.getByText('This label is from an earlier visit.')).toBeVisible()
  await page.getByRole('button', { name: 'Remove label' }).click()
  await expect(page.getByLabel('Size')).toHaveValue('')
  await expect(page.getByText('This label is from an earlier visit.')).toBeHidden()
  await expect(page.getByRole('button', { name: 'Remove label' })).toBeHidden()
  await expect.poll(async () => (await waitingPhotos(request)).length).toBe(0)
})

test('Save again after a lost answer makes no second item', async ({ page }) => {
  let lost = false
  await page.route('**/api/v1/items', async (r) => {
    if (r.request().method() !== 'POST' || lost) return r.continue()
    lost = true
    await r.fetch()
    await r.abort()
  })
  await page.goto('/items/new')
  await choose(page)
  await expect(guess(page, 'Navy')).toBeVisible()
  await page.getByText('Shirt', { exact: true }).click()
  await page.getByText('Navy', { exact: true }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('alert').filter({ hasText: /reach/ })).toBeVisible()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(cards(page).locator('img')).toBeVisible()
  await expect(cards(page)).toHaveCount(1)
})

test('a photo removed during its upload is gone without a trace', async ({ page, request }) => {
  const go = await hold(page, '**/api/v1/photos?kind=garment')
  await page.goto('/items/new')
  const sent = page.waitForRequest('**/api/v1/photos?kind=garment')
  await choose(page)
  await sent
  await page.getByRole('button', { name: 'Remove photo' }).click()
  const dropped = page.waitForResponse((r) => r.request().method() === 'DELETE')
  go()
  await dropped
  await expect(page.getByText('Looking at your photo\u2026')).toHaveCount(0)
  expect(await waitingPhotos(request)).toEqual([])
})

test('a colour you ticked is no longer a guess', async ({ page, request }) => {
  await tagger(request, { body: shirt })
  await page.goto('/items/new')
  await choose(page)
  await expect(guess(page, 'Navy')).toBeVisible()
  await page.getByText('Navy', { exact: true }).click()
  await expect(guess(page, 'Navy')).toHaveCount(0)
  await expect(page.getByRole('checkbox', { name: 'Navy' })).toBeChecked()
})

test('a label that did not upload is sent with Save', async ({ page }) => {
  await page.route('**/api/v1/photos?kind=label', (r) => r.abort())
  await page.goto('/items/new')
  await page.getByText('More details').click()
  await choose(page, 'Read the care label')
  await expect(page.getByText('Save tries again.')).toBeVisible()
  await page.getByText('Shirt', { exact: true }).click()
  await page.getByText('Navy', { exact: true }).click()
  const again = page.waitForResponse(/items\/\d+\/photos\?kind=label/)
  await page.getByRole('button', { name: 'Save' }).click()
  expect((await again).status()).toBe(201)
  await expect(cards(page)).toHaveCount(1)
})
