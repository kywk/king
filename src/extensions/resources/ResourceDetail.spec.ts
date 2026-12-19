import { expect, test } from '@playwright/test'

test('details fetch one projected record, preserve the list and hide rejected responses', async ({ page }) => {
  const origin = process.env.KING_UI_URL ?? 'http://127.0.0.1:8080'
  const admin = '/api/environments/dev/admin'
  const resources = {
    certificates: 'Certificates',
    ca_certificates: 'CA certificates',
    keys: 'Keys',
    'key-sets': 'Key Sets',
    vaults: 'Vaults',
  }
  const operations = [...Object.keys(resources), 'snis'].flatMap(kind =>
    ['list', 'get'].map(action => ({ id: kind + '.' + action })))
  const gets: string[] = []
  let denied = false
  await page.route(origin + '/api/**', route => {
    const path = new URL(route.request().url()).pathname
    expect(route.request().method()).toBe('GET')
    if (path === '/api/session') return route.fulfill({ json: { userId: 'test', displayName: 'Admin', role: 'Administrator', pageSize: 25, csrfToken: 'fixture' } })
    if (path === '/api/environments') return route.fulfill({ json: { data: [{ slug: 'dev', displayName: 'DEV', isProduction: false, capabilities: [] }] } })
    if (path === '/api/environments/dev/capabilities') return route.fulfill({ json: { revision: '1', scope: { environment: 'dev', workspaceId: null }, limitations: [], operations } })
    if (path === admin) return route.fulfill({ json: { version: '3.9.5', edition: 'community', configuration: { database: 'postgres' } } })
    if (path.endsWith('/item')) {
      gets.push(path)
      if (denied) return route.fulfill({ status: 403, json: { message: 'private-fixture' } })
      return route.fulfill({ json: {
        id: 'item', tags: ['detail-only'], certificate_info: { sha256: 'fingerprint' }, name: 'example', kid: 'kid1', prefix: 'test',
        key: 'private-fixture', pem: { private_key: 'private-fixture' }, jwk: 'private-fixture', config: { password: 'private-fixture' },
      } })
    }
    return route.fulfill({ json: { data: [{ id: 'item', tags: ['original'] }] } })
  })

  const dialog = page.getByRole('dialog')
  const open = page.getByRole('button', { name: 'View details' })
  for (const [kind, label] of Object.entries(resources)) {
    if (kind === 'certificates' || kind === 'keys') await page.goto(origin + '/dev/' + (kind === 'keys' ? 'secrets' : 'tls'))
    await page.getByRole('button', { name: label, exact: true }).click()
    await open.click()
    await expect(dialog).toContainText('detail-only')
    await expect(dialog).toContainText(kind.endsWith('certificates') ? 'fingerprint' : kind === 'keys' ? 'kid1' : kind === 'vaults' ? 'test' : 'example')
    await expect(dialog).not.toContainText('private-fixture')
    expect(gets.splice(0)).toEqual([admin + '/' + kind + '/item'])
    await dialog.getByRole('button', { name: 'Back to list' }).click()
    await expect(dialog).toHaveCount(0)
    await expect(page.getByText('Tags · original')).toBeVisible()

    denied = true
    await open.click()
    await expect(dialog.getByRole('alert')).toContainText('Unable to load details')
    await expect(dialog).not.toContainText(/private-fixture|detail-only/)
    expect(gets.splice(0)).toEqual([admin + '/' + kind + '/item'])
    await page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
    denied = false
  }
})
