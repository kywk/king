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

  const detail = page.locator('main').filter({ hasText: '· Details' }).last()
  const open = page.getByRole('link', { name: 'View details' })
  for (const [kind, label] of Object.entries(resources)) {
    const list = origin + '/dev/' + (kind.endsWith('certificates') ? 'tls' : 'secrets')
    const url = origin + '/dev/' + kind.replace('_', '-') + '/item'
    await page.goto(list)
    await page.getByRole('button', { name: label, exact: true }).click()
    await expect(open).toHaveAttribute('href', new URL(url).pathname)
    await open.click()
    await expect(page).toHaveURL(url)
    await expect(detail).toContainText('detail-only')
    await expect(detail).toContainText(kind.endsWith('certificates') ? 'fingerprint' : kind === 'keys' ? 'kid1' : kind === 'vaults' ? 'test' : 'example')
    await expect(page.locator('body')).not.toContainText('private-fixture')
    expect(gets.splice(0)).toEqual([admin + '/' + kind + '/item'])
    await page.goBack()
    await expect(open).toHaveAttribute('href', new URL(url).pathname)
    await page.goForward()
    await expect(detail).toContainText('detail-only')
    await page.reload()
    await expect(detail).toContainText('detail-only')
    expect(gets.splice(0)).toEqual(Array(2).fill(admin + '/' + kind + '/item'))
    await detail.getByRole('link', { name: 'Back to list' }).click()
    await expect(page).toHaveURL(list + '?tab=' + kind)
    await expect(page.getByText('Tags · original')).toBeVisible()

    denied = true
    await page.goto(url)
    await expect(detail.getByRole('alert')).toContainText('Unable to load details')
    await expect(page.locator('body')).not.toContainText(/private-fixture|detail-only/)
    expect(gets.splice(0)).toEqual([admin + '/' + kind + '/item'])
    denied = false
  }
})

test('direct access enforces environment, workspace and record capabilities', async ({ page }) => {
  const origin = process.env.KING_UI_URL ?? 'http://127.0.0.1:8080'
  const workspace = '11111111-1111-1111-1111-111111111111'
  const scoped = '/workspaces/' + workspace
  const gets: string[] = []
  await page.route(origin + '/api/**', route => {
    const path = new URL(route.request().url()).pathname
    const respond = (json: unknown) => route.fulfill({ json })
    if (path === '/api/session') return respond({ userId: 'test', displayName: 'Admin', role: 'Administrator', pageSize: 25, csrfToken: 'fixture' })
    if (path === '/api/environments') return respond({ data: ['dev', 'qa'].map(slug => ({
      slug, displayName: slug, isProduction: false, capabilities: [], enterpriseWorkspaces: slug === 'qa',
    })) })
    if (path.endsWith('/workspaces')) return respond({ data: [{ id: workspace, name: 'team' }] })
    if (path.endsWith('/capabilities')) {
      const environment = path.split('/')[3]
      const operations = ['ca_certificates.list', 'ca_certificates.get', 'keys.list', 'key-sets.list', 'vaults.list']
      if (environment === 'qa') operations.push('keys.get')
      return respond({
        revision: '1', scope: { environment, workspaceId: path.includes(scoped) ? workspace : null },
        limitations: [], operations: operations.map(id => ({ id })),
      })
    }
    if (path.endsWith('/admin')) return respond({ version: '3.9.5', edition: 'enterprise', configuration: { database: 'postgres' } })
    gets.push(path)
    if (path.endsWith('/item')) return respond({ id: 'item', tags: ['verified'] })
    if (path.endsWith('/wrong')) return respond({ id: 'other', tags: ['private-fixture'] })
    return respond({ data: [{ id: 'item' }] })
  })

  await page.goto(origin + '/dev/secrets')
  await expect(page.locator('p').filter({ hasText: /^item$/ })).toBeVisible()
  await expect(page.getByText('View details')).toHaveCount(0)
  gets.length = 0
  for (const path of ['/dev/keys/item', '/qa' + scoped + '/ca-certificates/item']) {
    await page.goto(origin + path)
    await expect(page.getByRole('heading', { name: '404' })).toBeVisible()
  }
  await page.goto(origin + '/qa/keys/item')
  await expect(page.getByRole('alert')).toContainText('do not have access')
  expect(gets).toEqual([])

  await page.goto(origin + '/qa/')
  await page.getByRole('link', { name: 'View details' }).click()
  await expect(page).toHaveURL(origin + '/qa/ca-certificates/item')
  await expect(page.getByText('verified')).toBeVisible()
  await page.reload()
  await expect(page.getByText('verified')).toBeVisible()
  await page.getByRole('link', { name: 'Back to list' }).click()
  await expect(page).toHaveURL(origin + '/qa/')
  await expect(page.getByRole('link', { name: 'View details' })).toBeVisible()
  expect(gets.splice(0)).toEqual(['', '/item', '/item', ''].map(suffix => '/api/environments/qa/admin/ca_certificates' + suffix))

  await page.goto(origin + '/qa' + scoped + '/keys/item')
  await expect(page.getByText('verified')).toBeVisible()
  await page.goto(origin + '/qa' + scoped + '/keys/wrong')
  await expect(page.getByRole('alert')).toContainText('Unable to load details')
  await expect(page.locator('body')).not.toContainText(/private-fixture|verified/)
  expect(gets).toEqual(['item', 'wrong'].map(id => '/api/environments/qa' + scoped + '/admin/keys/' + id))
})
