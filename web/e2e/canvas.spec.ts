import type { Locator, Page } from '@playwright/test'
import { accessible, expect, noSidewaysScroll, seed, sizes, test, type NewItem } from './help'

const clothes: NewItem[] = [
  { type: 'shirt', colours: ['white'], name: 'White shirt' },
  { type: 'shirt', colours: ['red'], name: 'Red shirt' },
  { type: 'chinos', colours: ['navy'], name: 'Navy chinos' },
  { type: 'loafers', colours: ['brown'], name: 'Brown loafers' },
  { type: 'bag', colours: ['black'], name: 'Black bag' },
]
const canvas = (page: Page) => page.getByRole('group', { name: 'Canvas' })
const piece = (page: Page, name: string) => canvas(page).getByRole('button', { name: `${name},` })

/** The centre of a piece as a share of the canvas. */
async function centre(page: Page, p: Locator) {
  const [c, b] = [await canvas(page).boundingBox(), await p.boundingBox()]
  if (!c || !b) throw new Error('not shown')
  return { x: (b.x + b.width / 2 - c.x) / c.width, y: (b.y + b.height / 2 - c.y) / c.height }
}
const saved = (page: Page) => page.getByRole('list', { name: 'Outfits' }).locator(':scope > li')

for (const [size, viewport] of Object.entries(sizes)) {
  test.describe(size, () => {
    test.use({ viewport })
    const other = size === 'phone' ? sizes.desktop : sizes.phone

    test('ticked clothes open on the canvas, each in its place', async ({ page, request }) => {
      await seed(request, ...clothes)
      await page.goto('/wardrobe')
      for (const n of ['White shirt', 'Navy chinos', 'Brown loafers']) await page.getByRole('checkbox', { name: `Pick ${n}` }).check()
      await expect(page.getByText('3 picked')).toBeVisible()
      await accessible(page)
      await page.getByRole('link', { name: 'Open on canvas' }).click()
      const [top, bottom, shoes] = [await centre(page, piece(page, 'White shirt')), await centre(page, piece(page, 'Navy chinos')), await centre(page, piece(page, 'Brown loafers'))]
      expect(top.y).toBeLessThan(bottom.y)
      expect(bottom.y).toBeLessThan(shoes.y)
      await expect(page.getByRole('status').filter({ hasText: /^For / })).not.toBeEmpty()
      await accessible(page)
      await noSidewaysScroll(page)
      await page.screenshot({ path: `test-results/canvas-${size}.png`, fullPage: true })
    })

    test('a dragged piece is in the same place at the other screen size', async ({ page, request }) => {
      const ids = await seed(request, ...clothes)
      await page.goto(`/canvas?items=${ids[0]},${ids[2]}`)
      const shirt = piece(page, 'White shirt')
      await expect(shirt).toBeVisible()
      const box = await shirt.boundingBox()
      if (!box) throw new Error('not shown')
      const before = await centre(page, shirt)
      await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
      await page.mouse.down()
      await page.mouse.move(box.x + box.width / 2 - 60, box.y + box.height / 2 + 30, { steps: 5 })
      await page.mouse.up()
      const there = await centre(page, shirt)
      expect(there.x).toBeLessThan(before.x - 0.05)
      expect(there.y).toBeGreaterThan(before.y + 0.02)
      await page.getByLabel('Name').fill('Dragged')
      await page.getByRole('button', { name: 'Save' }).click()
      await expect(page).toHaveURL(/\/outfits$/)
      await page.setViewportSize(other)
      await saved(page).filter({ hasText: 'Dragged' }).getByRole('link', { name: /^Edit/ }).click()
      const again = await centre(page, piece(page, 'White shirt'))
      expect(Math.abs(again.x - there.x)).toBeLessThan(0.01)
      expect(Math.abs(again.y - there.y)).toBeLessThan(0.01)
    })

    test('outfits can be worn, renamed and deleted', async ({ page, request }) => {
      const ids = await seed(request, ...clothes)
      await request.post('/api/v1/outfits', { data: { name: 'Friday', source: 'picked', pieces: ids.slice(1, 4).map((item_id) => ({ item_id })) } })
      await page.goto('/outfits')
      const card = saved(page).first()
      await expect(card).toContainText('Friday')
      await expect(card).toContainText('Not worn yet')
      await accessible(page)
      await noSidewaysScroll(page)
      await page.screenshot({ path: `test-results/outfits-${size}.png`, fullPage: true })
      await card.getByRole('button', { name: 'Wear this' }).dblclick()
      await expect(card.getByRole('button', { name: 'Worn today' })).toBeVisible()
      expect((await (await request.get('/api/v1/wears')).json()).wears).toHaveLength(1)
      await card.getByRole('button', { name: /^Rename/ }).click()
      await page.getByRole('dialog').getByLabel('Name').fill('Monday')
      await accessible(page)
      await page.getByRole('dialog').getByRole('button', { name: 'Rename' }).click()
      await expect(card).toContainText('Monday')
      await card.getByRole('button', { name: /^Delete/ }).click()
      await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click()
      await expect(page.getByRole('heading', { name: 'No outfits yet' })).toBeVisible()
      await accessible(page)
    })
  })
}

test('the arrows swap the shirt and the advice follows', async ({ page, request }) => {
  const ids = await seed(request, ...clothes)
  await page.goto(`/canvas?items=${ids[0]},${ids[2]},${ids[3]}`)
  await piece(page, 'White shirt').click()
  const advice = page.getByRole('status').filter({ hasText: /^For / })
  await expect(advice).toContainText('go together')
  const checked = page.waitForResponse('**/outfits/check')
  await page.getByRole('button', { name: 'Next top' }).click()
  await expect(piece(page, 'Red shirt')).toBeVisible()
  await expect(piece(page, 'White shirt')).toHaveCount(0)
  const { reasons } = await (await checked).json()
  await expect(advice).toContainText(reasons[0])
  await page.getByRole('button', { name: 'Previous top' }).click()
  await expect(piece(page, 'White shirt')).toBeVisible()
})

test('the keyboard alone can arrange, undo and save', async ({ page, request }) => {
  const ids = await seed(request, ...clothes)
  await page.goto(`/canvas?items=${ids[0]},${ids[2]}`)
  await expect(piece(page, 'White shirt')).toBeVisible()
  const tabTo = async (text: RegExp) => {
    for (let i = 0; i < 80; i++) {
      await page.keyboard.press('Tab')
      if (text.test(await page.evaluate(() => document.activeElement?.getAttribute('aria-label') ?? (document.activeElement as HTMLElement).innerText ?? ''))) return
    }
    throw new Error(`never reached ${text}`)
  }
  await tabTo(/^White shirt,/)
  const shirt = piece(page, 'White shirt')
  const start = await centre(page, shirt)
  const small = (await shirt.boundingBox())?.height ?? 0
  await page.keyboard.press('ArrowRight')
  const one = await centre(page, shirt)
  await page.keyboard.press('Shift+ArrowRight')
  const five = await centre(page, shirt)
  expect(one.x - start.x).toBeCloseTo(0.01, 2)
  expect(five.x - one.x).toBeCloseTo(0.05, 2)
  await page.keyboard.press('+')
  expect((await shirt.boundingBox())?.height ?? 0).toBeGreaterThan(small)
  await page.keyboard.press('-')
  const z = () => shirt.evaluate((e) => Number(getComputedStyle(e).zIndex))
  const layer = await z()
  await page.keyboard.press('[')
  expect(await z()).toBeLessThan(layer)
  await page.keyboard.press(']')
  expect(await z()).toBe(layer)
  await page.keyboard.press('Delete')
  await expect(shirt).toHaveCount(0)
  await expect(piece(page, 'Navy chinos')).toBeFocused()
  await tabTo(/^Undo$/)
  await page.keyboard.press('Enter')
  await expect(shirt).toBeVisible()
  await tabTo(/^Save$/)
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/outfits$/)
})

test('the same things can be done with buttons', async ({ page, request }) => {
  const ids = await seed(request, ...clothes)
  await page.goto(`/canvas?items=${ids[0]},${ids[2]}`)
  const shirt = piece(page, 'White shirt')
  await shirt.click()
  await page.getByText('Move and resize').click()
  const start = await centre(page, shirt)
  const height = (await shirt.boundingBox())?.height ?? 0
  await page.getByRole('button', { name: 'Left', exact: true }).click()
  await page.getByRole('button', { name: 'Down', exact: true }).click()
  await page.getByRole('button', { name: 'Bigger' }).click()
  const now = await centre(page, shirt)
  expect(now.x).toBeLessThan(start.x)
  expect(now.y).toBeGreaterThan(start.y)
  expect((await shirt.boundingBox())?.height ?? 0).toBeGreaterThan(height)
  await accessible(page)
  await page.getByRole('button', { name: 'Usual place' }).click()
  expect((await centre(page, shirt)).x).toBeCloseTo(start.x, 2)
  for (let i = 0; i < 4; i++) await page.getByRole('button', { name: 'Undo' }).click()
  await expect(page.getByRole('button', { name: 'Undo' })).toBeDisabled()
  await page.getByRole('button', { name: 'Take off' }).click()
  await expect(shirt).toHaveCount(0)
})

test('a clash is advice, not a wall', async ({ page, request }) => {
  const ids = await seed(request,
    { type: 'shirt', colours: ['red'], name: 'Red shirt' }, { type: 'chinos', colours: ['green'], name: 'Green chinos' }, { type: 'loafers', colours: ['blue'], name: 'Blue loafers' })
  await page.goto(`/canvas?items=${ids.join(',')}`)
  await expect(page.getByText('Three strong colours')).toBeVisible()
  await page.getByRole('button', { name: 'Save' }).dblclick()
  await expect(saved(page)).toHaveCount(1)
})

test('pieces are added from the side, by kind and colour', async ({ page, request }) => {
  await seed(request, ...clothes)
  await page.goto('/canvas')
  const side = page.getByRole('region', { name: 'Pieces' })
  await expect(page.getByText('Pick a piece to start')).toBeVisible()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('alert')).toContainText('Add a piece first')
  await side.getByLabel('Colour').selectOption('red')
  await expect(side.getByRole('listitem')).toHaveCount(1)
  await side.getByRole('button', { name: 'Red shirt' }).click()
  await expect(piece(page, 'Red shirt')).toBeVisible()
  await side.getByLabel('Colour').selectOption('')
  await side.getByLabel('Kind').selectOption('bag')
  await side.getByRole('button', { name: 'Black bag' }).click()
  await expect(piece(page, 'Black bag')).toBeVisible()
  await expect(side.getByRole('button', { name: 'Black bag' })).toHaveAttribute('aria-pressed', 'true')
  await side.getByRole('button', { name: 'Black bag' }).click()
  await expect(piece(page, 'Black bag')).toHaveCount(0)
})

test('leaving with unsaved changes asks first', async ({ page, request }) => {
  const ids = await seed(request, ...clothes)
  await page.goto('/wardrobe')
  await page.getByRole('checkbox', { name: 'Pick White shirt' }).check()
  await page.getByRole('link', { name: 'Open on canvas' }).click()
  await expect(piece(page, 'White shirt')).toBeVisible()
  await piece(page, 'White shirt').press('ArrowLeft')
  await page.getByRole('link', { name: 'Today' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Stay' }).click()
  await expect(piece(page, 'White shirt')).toBeVisible()
  await page.goBack()
  await expect(page.getByRole('dialog')).toBeVisible()
  await expect(page).toHaveURL(`/canvas?items=${ids[0]}`)
  await page.getByRole('dialog').getByRole('button', { name: 'Leave' }).click()
  await expect(page).toHaveURL(/\/wardrobe$/)
  await page.goForward()
  await expect(piece(page, 'White shirt')).toBeVisible()
  await page.getByRole('link', { name: 'Today' }).click() // nothing changed: no question
  await expect(page.getByRole('heading', { name: 'What to wear today' })).toBeVisible()
})

test('wearing from the canvas counts once', async ({ page, request }) => {
  const ids = await seed(request, ...clothes)
  await page.goto(`/canvas?items=${ids[0]},${ids[2]}&source=suggested`)
  await page.getByRole('button', { name: 'Wear this' }).dblclick()
  await expect(page.getByRole('button', { name: 'Worn today' })).toBeVisible()
  expect((await (await request.get('/api/v1/wears')).json()).wears).toHaveLength(1)
  await page.goto(`/items/${ids[0]}`)
  await expect(page.getByText('Worn once, today')).toBeVisible()
})

test.describe('with a finger', () => {
  test.use({ viewport: sizes.phone, hasTouch: true, isMobile: true })
  test('dragging a piece does not scroll the page; elsewhere it does', async ({ page, request }) => {
    const ids = await seed(request, ...clothes)
    await page.goto(`/canvas?items=${ids[0]},${ids[2]}`)
    const shirt = piece(page, 'White shirt')
    await expect(shirt).toBeVisible()
    const cdp = await page.context().newCDPSession(page)
    const swipe = async (x: number, y: number, dy: number) => {
      await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] })
      for (let i = 1; i <= 8; i++) await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x, y: y + (dy * i) / 8 }] })
      await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
      await page.waitForTimeout(300)
    }
    const b = await shirt.boundingBox()
    if (!b) throw new Error('not shown')
    const start = await centre(page, shirt)
    await swipe(b.x + b.width / 2, b.y + b.height / 2, -60)
    expect(await page.evaluate(() => scrollY)).toBe(0)
    expect((await centre(page, shirt)).y).toBeLessThan(start.y - 0.05)
    await swipe(180, 740, -200)
    expect(await page.evaluate(() => scrollY)).toBeGreaterThan(50)
  })
})

test('a piece whose type changed is still shown, and the canvas says when it no longer fits', async ({ page, request }) => {
  const [shirt, coat] = await seed(request, { type: 'shirt', colours: ['white'], name: 'White shirt' }, { type: 'coat', colours: ['black'], name: 'Black coat' })
  const made = await (await request.post('/api/v1/outfits', { data: { source: 'picked', pieces: [{ item_id: shirt }, { item_id: coat }] } })).json()
  await request.patch(`/api/v1/items/${shirt}`, { data: { type: 'jacket' } })
  await page.goto('/outfits')
  await expect(saved(page).first().locator('.piece')).toHaveCount(2)
  await page.goto(`/canvas/${made.id}`)
  await expect(piece(page, 'Black coat')).toBeVisible()
  await expect(page.getByRole('alert')).toContainText('White shirt')
})

test('while it saves nothing can change, and a failure keeps the work', async ({ page, request }) => {
  const ids = await seed(request, ...clothes)
  await page.goto(`/canvas?items=${ids[0]},${ids[2]}`)
  await expect(piece(page, 'White shirt')).toBeVisible()
  await page.route('**/api/v1/outfits', async (r) => {
    await new Promise((done) => setTimeout(done, 700))
    await r.abort()
  })
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Saving')).toBeVisible()
  await page.getByText('\u203a').click({ force: true, timeout: 500 }).catch(() => undefined)
  await expect(page.getByRole('alert')).toContainText('cannot be reached')
  await expect(piece(page, 'White shirt')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Save' })).toBeFocused()
})

test('"Worn today" is only for the pieces that were worn', async ({ page, request }) => {
  const ids = await seed(request, ...clothes)
  await page.goto(`/canvas?items=${ids[0]},${ids[2]}`)
  await page.route('**/api/v1/wears', async (r) => {
    await new Promise((done) => setTimeout(done, 600))
    await r.continue()
  })
  const answer = page.waitForResponse('**/api/v1/wears')
  await page.getByRole('button', { name: 'Wear this' }).click()
  await page.getByRole('button', { name: 'Next top' }).click()
  await answer
  await page.waitForTimeout(200)
  await expect(page.getByRole('button', { name: 'Wear this' })).toBeVisible()
  await page.getByRole('button', { name: 'Previous top' }).click()
  await expect(page.getByRole('button', { name: 'Worn today' })).toBeVisible()
})

test.describe('on a phone', () => {
  test.use({ viewport: sizes.phone })
  test('after saving, Outfits opens at the top', async ({ page, request }) => {
    const ids = await seed(request, ...clothes)
    for (const id of ids) await request.post('/api/v1/outfits', { data: { source: 'picked', pieces: [{ item_id: id }] } })
    await page.goto(`/canvas?items=${ids[0]},${ids[2]}`)
    await page.getByLabel('Name').fill('Late')
    expect(await page.evaluate(() => scrollY)).toBeGreaterThan(50)
    await page.getByRole('button', { name: 'Save' }).click()
    await expect(saved(page).first()).toContainText('Late')
    expect(await page.evaluate(() => scrollY)).toBe(0)
  })
})

test('Back right after Stay asks again', async ({ page, request }) => {
  const ids = await seed(request, ...clothes)
  await page.goto('/wardrobe')
  await page.getByRole('checkbox', { name: 'Pick White shirt' }).check()
  await page.getByRole('link', { name: 'Open on canvas' }).click()
  await piece(page, 'White shirt').press('ArrowLeft')
  await page.getByRole('link', { name: 'Today' }).click()
  // Back can arrive before the browser says that the question has closed.
  await page.getByRole('dialog').getByRole('button', { name: 'Stay' }).evaluate(async (b: HTMLElement) => {
    b.click()
    for (let i = 0; i < 20; i++) await Promise.resolve()
    history.replaceState({ ...history.state, at: 0 }, '')
    dispatchEvent(new PopStateEvent('popstate'))
  })
  await expect(page.getByRole('dialog')).toBeVisible()
  await expect(page).toHaveURL(`/canvas?items=${ids[0]}`)
})
