import { expect, test } from '@playwright/test'

for (const production of [false, true]) {
  const slug = production ? 'prod' : 'dev'
  const list = production ? '/routes/r1/plugins' : '/plugins'

  test(`${slug} toggles only enabled on ${list}`, async ({ page }) => {
    const origin = process.env.KING_UI_URL ?? 'http://127.0.0.1:8080'
    const base = '/api/environments/' + slug
    const plugin = production
      ? { name: 'rate-limiting', config: { policy: 'local', minute: 10, redis: { host: 'custom.invalid' } } }
      : { name: 'cors', config: { origins: ['*'] } }
    const row = { id: 'p1', ...plugin, enabled: true, tags: ['old'], route: production ? { id: 'r1' } : null }
    let reads = 0
    const previews: unknown[] = []
    const patches: unknown[] = []
    await page.route(origin + '/api/**', async route => {
      const request = route.request()
      switch (new URL(request.url()).pathname) {
        case '/api/session':
          return route.fulfill({ json: { userId: 'test', displayName: 'Admin', role: 'Administrator', pageSize: 25, csrfToken: 'fixture' } })
        case '/api/environments':
          return route.fulfill({ json: { data: [{ slug, displayName: slug, isProduction: production, capabilities: ['plugins.read', 'plugins.write', 'routes.read'] }] } })
        case base + '/capabilities':
          return route.fulfill({ json: {
            revision: '1', scope: { environment: slug, workspaceId: null }, limitations: [],
            operations: [{ id: 'routes.get' }, { id: 'plugins.list' }, { id: 'plugins.update', plugin: plugin.name, scopes: [production ? 'route' : 'global'] }],
          } })
        case base + '/admin':
          return route.fulfill({ json: { version: '3.9.5', edition: 'community', king_write_supported: true, plugins: { available_on_server: { [plugin.name]: true } } } })
        case base + '/admin/routes/r1':
          return route.fulfill({ json: { id: 'r1', name: 'route' } })
        case base + '/admin' + list:
          reads++
          return route.fulfill({ headers: { 'Cache-Control': 'no-store' }, json: { data: [row], next: null } })
        case base + '/previews':
          previews.push(request.postDataJSON())
          return route.fulfill({ json: { previewId: String(previews.length), expiresAt: new Date(Date.now() + 60000).toISOString(), diff: [] } })
        case base + '/admin' + list + '/p1':
          expect(request.method()).toBe('PATCH')
          if (production) expect(request.headers()['x-king-preview']).toBe(String(previews.length))
          patches.push(request.postDataJSON())
          if (production && patches.length === 1) {
            row.enabled = false
            return route.fulfill({ status: 409, json: { kingCode: 'STALE_PREVIEW' } })
          }
          Object.assign(row, request.postDataJSON())
          return route.fulfill({ json: row })
        default:
          throw new Error(request.url())
      }
    })
    await page.goto(origin + '/' + slug + list)
    const toggle = page.locator('tbody .k-input-switch')
    await expect(toggle).toBeVisible()
    row.tags = ['new']
    const change = async (enabled: boolean, cancel = false) => {
      await toggle.click()
      await page.getByRole('button', { name: enabled ? /enable/i : /disable/i }).click()
      if (production) {
        const dialog = page.locator('dialog[open]')
        await expect(dialog).toBeVisible()
        expect(previews[previews.length - 1]).toEqual({ method: 'PATCH', path: list + '/p1', body: { enabled } })
        await dialog.getByRole('button', { name: cancel ? 'Cancel' : 'Confirm changes', exact: true }).click()
        await expect(dialog).toHaveCount(0)
      }
    }
    if (production) {
      await change(false, true)
      await expect.poll(() => reads).toBe(2)
      expect(patches).toEqual([])
      await change(false)
      await expect.poll(() => reads).toBe(3)
      expect(patches).toEqual([{ enabled: false }])
      // Another writer disabled it. The reloaded switch must now offer Enable.
      await change(true)
      await expect.poll(() => row.enabled).toBe(true)
      expect(previews).toHaveLength(3)
    }
    for (const enabled of [false, true]) {
      await change(enabled)
      await expect.poll(() => row.enabled).toBe(enabled)
      expect(patches[patches.length - 1]).toEqual({ enabled })
      expect(row.tags).toEqual(['new'])
    }
  })
}
