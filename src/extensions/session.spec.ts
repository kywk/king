import { expect, test } from '@playwright/test'

// Run against the local Vite server. No IdP or Gateway is required.
test('an authorized list refetches with the saved page size and remains read only', async ({ page }) => {
  const origin = process.env.KING_UI_URL ?? 'http://127.0.0.1:8080'
  const admin = '/api/environments/dev/admin'
  const sizes: string[] = []
  await page.route(origin + '/api/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    switch (url.pathname) {
      case '/api/session':
        return route.fulfill({ json: { userId: 'test', displayName: 'Admin', role: 'Administrator', pageSize: 25, csrfToken: 'fixture' } })
      case '/api/environments':
        return route.fulfill({ json: { data: [
          { slug: 'dev', displayName: 'DEV', isProduction: false, capabilities: ['services.read', 'services.write'] },
        ] } })
      case admin:
        return route.fulfill({ json: { version: '3.9.5', edition: 'community' } })
      case admin + '/services':
        expect(request.method()).toBe('GET')
        sizes.push(url.searchParams.get('size') ?? '')
        return route.fulfill({ json: { data: [], next: null } })
      case '/api/preferences':
        expect(request.method()).toBe('PATCH')
        expect(request.headers()['x-csrf-token']).toBe('fixture')
        expect(request.postDataJSON()).toEqual({ pageSize: 50 })
        return route.fulfill({ status: 204 })
      default:
        throw new Error('Unexpected management request')
    }
  })

  await page.goto(origin + '/dev/services')
  await expect.poll(() => sizes).toEqual(['25'])
  await expect(page.getByText('Read only')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Routes' })).toHaveCount(0)
  await page.getByLabel('Rows per page').selectOption('50')
  await expect.poll(() => sizes).toEqual(['25', '50'])
  await page.goto(origin + '/dev/services/create')
  await expect(page.getByText('404', { exact: true })).toBeVisible()
})
