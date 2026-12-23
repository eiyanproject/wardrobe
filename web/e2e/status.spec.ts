import { accessible, expect, noSidewaysScroll, seed, sizes, test } from './help'

for (const [size, viewport] of Object.entries(sizes)) {
  test.describe(size, () => {
    test.use({ viewport })

    test('status shows what runs and what went wrong', async ({ page, request }) => {
      const [id] = await seed(request, { type: 'hat', colours: ['red'] })
      await request.post(`/api/v1/items/${id}/photos?kind=garment`, { multipart: { photo: { name: 'a.jpg', mimeType: 'image/jpeg', buffer: Buffer.from('x') } } })
      await request.post('/api/v1/telemetry', { data: { type: 'error', message: 'a button fell off', page: '/wardrobe' } })
      await page.goto('/wardrobe')
      await page.getByRole('link', { name: 'Status' }).click()
      await expect(page.getByRole('heading', { name: 'Status', level: 1 })).toBeVisible()
      await expect(page.getByRole('term').filter({ hasText: 'Version' })).toBeVisible()
      await expect(page.getByText('Not set up')).toBeVisible()
      await expect(page.getByText('0 MB')).toBeVisible()
      const errors = page.getByRole('list', { name: 'Recent errors' }).getByRole('listitem')
      await expect(errors.first()).toContainText('a button fell off')
      await expect(errors.first()).toContainText(/[0-9a-f]{16}/)
      await expect(errors.first()).toContainText('/wardrobe')
      await accessible(page)
      await noSidewaysScroll(page)
      await page.screenshot({ path: `test-results/status-${size}.png` })
    })
  })
}
