import { accessible, expect, noSidewaysScroll, seed, six, sizes, test } from './help'

for (const [size, viewport] of Object.entries(sizes)) {
  test.describe(size, () => {
    test.use({ viewport })
    const phone = size === 'phone'

    test('an empty wardrobe invites the first item', async ({ page }) => {
      await page.goto('/wardrobe')
      await expect(page.getByRole('heading', { name: 'Nothing here yet' })).toBeVisible()
      await expect(page.getByRole('link', { name: 'Add clothes' }).first()).toHaveAttribute('href', '/items/new')
      await accessible(page)
    })

    test('filters show the right clothes, stay in the address and survive Back', async ({ page, request }) => {
      await seed(request, ...six)
      await page.goto('/wardrobe')
      const cards = page.getByRole('list', { name: 'Clothes' }).getByRole('listitem')
      await expect(cards).toHaveCount(6)
      if (phone) await page.getByRole('button', { name: 'Filters' }).click()
      await page.getByRole('checkbox', { name: 'Navy' }).check()
      await page.getByRole('checkbox', { name: 'Winter' }).check()
      if (phone) await page.getByRole('button', { name: 'Show 2 items' }).click()
      await expect(cards).toHaveCount(2)
      await expect(cards.first()).toContainText('Wool overcoat')
      await expect(cards.last()).toContainText('Lambswool sweater')
      await expect(page).toHaveURL(/colour=navy/)
      await expect(page).toHaveURL(/season=winter/)
      await accessible(page)

      await page.getByRole('link', { name: /Wool overcoat/ }).click()
      await expect(page).toHaveURL(/\/items\/\d+$/)
      await page.goBack()
      await expect(cards).toHaveCount(2)
      if (phone) await page.getByRole('button', { name: 'Filters (2)' }).click()
      await expect(page.getByRole('checkbox', { name: 'Navy' })).toBeChecked()
      await expect(page.getByRole('checkbox', { name: 'Red', exact: true })).not.toBeChecked()
      if (phone) await accessible(page)
    })

    test('no match offers a way out', async ({ page, request }) => {
      await seed(request, ...six)
      await page.goto('/wardrobe?type=hat')
      await expect(page.getByRole('heading', { name: 'Nothing matches these filters' })).toBeVisible()
      await page.getByRole('main').getByRole('button', { name: 'Clear filters' }).first().click()
      await expect(page.getByRole('list', { name: 'Clothes' }).getByRole('listitem')).toHaveCount(6)
      await expect(page).toHaveURL(/\/wardrobe$/)
    })

    test('nothing scrolls sideways', async ({ page, request }) => {
      await seed(request, ...six, { type: 'coat', colours: ['grey'], name: 'A'.repeat(80) })
      await page.goto('/wardrobe')
      await expect(page.getByRole('listitem').first()).toBeVisible()
      await noSidewaysScroll(page)
      await page.screenshot({ path: `test-results/wardrobe-${size}.png`, fullPage: true })
    })
  })
}

test('the keyboard alone can filter and open an item', async ({ page, request }) => {
  await seed(request, ...six)
  await page.goto('/wardrobe')
  await expect(page.getByRole('list', { name: 'Clothes' }).getByRole('listitem')).toHaveCount(6)
  const focused = () => page.evaluate(() => {
    const e = document.activeElement as HTMLElement
    return (e as HTMLInputElement).labels?.[0]?.innerText ?? e.innerText ?? ''
  })
  const tabTo = async (text: string) => {
    for (let i = 0; i < 90; i++) {
      await page.keyboard.press('Tab')
      if ((await focused()).includes(text)) return
    }
    throw new Error(`never reached ${text}`)
  }
  await tabTo('Navy')
  await page.keyboard.press('Space')
  await expect(page.getByRole('listitem').filter({ hasText: 'Pocket tee' })).toBeVisible()
  await expect(page.getByRole('list', { name: 'Clothes' }).getByRole('listitem')).toHaveCount(3)
  expect(await focused()).toContain('Navy') // the filter keeps the focus
  await tabTo('Pocket tee')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/items\/\d+$/)
})

test('a failed load says so and can be tried again', async ({ page }) => {
  let broken = true
  await page.route('**/api/v1/items*', (r) =>
    broken ? r.fulfill({ status: 500, json: { error: { code: 'internal', message: 'Something went wrong. Try again.', request_id: 'abc123' } } }) : r.continue())
  await page.goto('/wardrobe')
  await expect(page.getByRole('alert')).toContainText('Something went wrong. Try again.')
  await expect(page.getByRole('alert')).toContainText('abc123')
  broken = false
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByRole('heading', { name: 'Nothing here yet' })).toBeVisible()
})

test('script errors reach the server', async ({ page }) => {
  await page.goto('/wardrobe')
  const sent = page.waitForRequest((r) => r.url().endsWith('/telemetry') && (r.postData() ?? '').includes('"error"'))
  await page.evaluate(() => { window.dispatchEvent(new ErrorEvent('error', { message: 'boom', error: new Error('boom') })) })
  expect((await sent).postDataJSON()).toMatchObject({ type: 'error', message: 'boom', page: '/wardrobe' })
})
