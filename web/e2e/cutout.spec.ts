import { accessible, expect, noSidewaysScroll, seed, sizes, tagger, test } from './help'

for (const [size, viewport] of Object.entries(sizes)) {
  test.describe(size, () => {
    test.use({ viewport })
    test('the canvas shows the garment without its background, unless you prefer the photo', async ({ page, request }) => {
      await tagger(request, { cutout: true })
      const [shirt, hat] = await seed(request, { type: 'shirt', colours: ['red'], name: 'Red shirt' }, { type: 'jeans', colours: ['navy'], name: 'Jeans' })
      const item = async () => await (await request.get(`/api/v1/items/${shirt}`)).json()
      const { readFileSync } = await import('node:fs')
      await request.post(`/api/v1/items/${shirt}/photos?kind=garment`, { multipart: { photo: { name: 'a.jpg', mimeType: 'image/jpeg', buffer: readFileSync('e2e/sideways.jpg') } } })
      await expect.poll(async () => (await item()).cutout_id).not.toBeNull()
      const { photo_id, cutout_id } = await item()

      const piece = page.getByRole('button', { name: /^Red shirt,/ })
      const picture = piece.locator('img')
      await page.goto(`/canvas?items=${shirt},${hat}`)
      await expect(picture).toHaveAttribute('src', `/api/v1/photos/${cutout_id}`)
      await expect(picture).toHaveAttribute('alt', '') // the button has the name
      await expect.poll(() => picture.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(60)
      expect(await piece.evaluate((e) => getComputedStyle(e).mixBlendMode)).toBe('normal') // nothing shines through
      await accessible(page)
      await page.screenshot({ path: `test-results/cutout-${size}.png` })

      const plain = page.getByRole('checkbox', { name: 'Use plain photo on the canvas' })
      const shown = page.getByAltText('Photo of Red shirt')
      await page.goto(`/items/${shirt}`)
      await expect(shown).toHaveAttribute('src', `/api/v1/photos/${cutout_id}`)
      await plain.check()
      await expect(shown).toHaveAttribute('src', `/api/v1/photos/${photo_id}`)
      await accessible(page)
      await noSidewaysScroll(page)
      await page.getByRole('button', { name: 'Save' }).click()
      await expect.poll(async () => (await item()).plain_photo).toBe(true)
      await page.goto(`/canvas?items=${shirt},${hat}`)
      await expect(picture).toHaveAttribute('src', `/api/v1/photos/${photo_id}`)
      expect(await piece.evaluate((e) => getComputedStyle(e).mixBlendMode)).toBe('multiply')

      await page.goto(`/items/${shirt}`)
      await expect(plain).toBeChecked()
      await plain.uncheck()
      await page.getByRole('button', { name: 'Save' }).click()
      await expect.poll(async () => (await item()).plain_photo).toBe(false)
    })
  })
}

test('a photo without a cut-out offers no choice', async ({ page, request }) => {
  const [id] = await seed(request, { type: 'shirt', colours: ['red'], name: 'Red shirt' })
  await page.goto(`/items/${id}`)
  await expect(page.getByRole('heading', { name: 'Red shirt' })).toBeVisible()
  await expect(page.getByText('Use plain photo on the canvas')).toHaveCount(0)
})
