import { expect, test } from '@playwright/test'

test('only a manager can preview and confirm a King group mapping', async ({ page }) => {
  const origin = process.env.KING_UI_URL ?? 'http://127.0.0.1:8080'
  const base = '/api/environments/dev/governance'
  let manager = false
  let applied = false
  const change = { kind: 'group', slug: 'dev', id: 'ops', enabled: true }
  await page.route(origin + '/api/**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'POST') {
      expect(request.headers()['x-csrf-token']).toBe('fixture')
      expect(request.postDataJSON()).toEqual(change)
    }
    switch (path) {
      case '/api/session':
        return route.fulfill({ json: { userId: '1', displayName: 'Admin', role: 'Administrator', pageSize: 25, csrfToken: 'fixture' } })
      case '/api/environments':
        return route.fulfill({ json: { data: [{ slug: 'dev', displayName: 'Dev', isProduction: false, capabilities: manager ? ['king.governance'] : [] }] } })
      case '/api/environments/dev/capabilities':
        return route.fulfill({ json: { revision: '1', scope: { environment: 'dev', workspaceId: null }, limitations: ['ROOT_UNAVAILABLE'], operations: [{ id: 'services.list' }] } })
      case '/api/environments/dev/admin/services':
        return route.fulfill({ json: { data: [], next: null } })
      case base + '/previews':
        return route.fulfill({ json: { diff: change, previewId: 'once', expiresAt: new Date(Date.now() + 120000) } })
      case base:
        if (request.method() === 'GET') {
          return route.fulfill({ json: { data: [
            { slug: 'dev', displayName: 'Dev', enabled: true, exists: true, groups: [{ id: 'ops', name: 'ops', granted: false }], people: [] },
            { slug: 'prod', displayName: '', enabled: false, exists: false, isProduction: true },
          ] } })
        }
        expect(request.headers()['x-king-preview']).toBe('once')
        applied = true
        return route.fulfill({ json: { requestId: 'audit' } })
      default:
        throw new Error('Unexpected request ' + path)
    }
  })
  await page.goto(origin + '/dev/services')
  const button = page.getByRole('button', { name: 'King governance' })
  await expect(page.getByText('Read only')).toBeVisible()
  await expect(button).toHaveCount(0)
  manager = true
  await page.reload()
  await button.click()
  const select = page.getByLabel('Managed environment')
  await expect(select).toHaveCSS('height', '40px')
  await select.focus()
  await select.press('p')
  await select.press('Tab')
  await expect(select).toHaveValue('prod')
  await expect(page.getByLabel('Enabled', { exact: true })).toBeDisabled()
  await select.selectOption('dev')
  await page.getByRole('button', { name: 'Preview grant' }).click()
  await expect(page.getByText('Grant Administrator · group · ops')).toBeVisible()
  expect(applied).toBe(false)
  await page.getByRole('button', { name: 'Confirm change' }).click()
  await expect.poll(() => applied).toBe(true)
})
