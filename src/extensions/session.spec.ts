import { expect, test } from '@playwright/test'

// Run against the local Vite server. No IdP or Gateway is required.
test('a services-only grant hides Routes and blocks direct creation', async ({ page }) => {
  const origin = process.env.KING_UI_URL ?? 'http://127.0.0.1:8080'
  const admin = '/api/environments/dev/admin'
  await page.route(origin + '/api/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    switch (url.pathname) {
      case '/api/session':
        return route.fulfill({ json: { userId: 'test', displayName: 'Admin', role: 'Administrator', pageSize: 25, csrfToken: 'fixture' } })
      case '/api/environments':
        return route.fulfill({ json: { data: [
          { slug: 'dev', displayName: 'DEV', isProduction: false, capabilities: ['services.read'] },
        ] } })
      case admin:
        return route.fulfill({ json: { version: '3.9.5', edition: 'community' } })
      case admin + '/services':
        expect(request.method()).toBe('GET')
        return route.fulfill({ json: { data: [], next: null } })
      default:
        throw new Error('Unexpected management request')
    }
  })

  await page.goto(origin + '/dev/services')
  await expect(page.getByText('Read only')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Routes' })).toHaveCount(0)
  await page.goto(origin + '/dev/services/create')
  await expect(page.getByText('404', { exact: true })).toBeVisible()
})
