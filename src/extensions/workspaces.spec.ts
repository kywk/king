import { test, expect } from '@playwright/test'

test('workspace selection stays in each tab and management requires global confirmation', async ({ page, context }) => {
  const origin = process.env.KING_UI_URL ?? 'http://127.0.0.1:8080'
  const env = '/api/environments/dev'
  const first = '11111111-1111-1111-1111-111111111111'
  const second = '22222222-2222-2222-2222-222222222222'
  const data = [{ id: first, name: 'default' }, { id: second, name: 'team' }]
  let created = false
  await context.route(origin + '/api/**', async route => {
    const req = route.request()
    const path = new URL(req.url()).pathname
    const respond = (json: unknown) => route.fulfill({ json })
    if (path === '/api/session') return respond({ userId: 'test', displayName: 'Admin', role: 'Administrator', pageSize: 25, csrfToken: 'test' })
    if (path === '/api/environments') return respond({ data: [{ slug: 'dev', displayName: 'Dev', isProduction: false, capabilities: [], enterpriseWorkspaces: true }] })
    if (path === env + '/workspaces') return respond({ data })
    if (path === env + '/admin/workspaces') {
      if (req.method() === 'POST') {
        expect(req.headers()['x-king-preview']).toBe('proof')
        created = true
        return respond({ name: 'new' })
      }
      return respond({ data })
    }
    if (path === env + '/previews') {
      expect(req.postDataJSON()).toEqual({ method: 'POST', path: '/workspaces', body: { name: 'new' } })
      return respond({ previewId: 'proof', expiresAt: new Date(Date.now() + 120000), diff: [] })
    }
    if (path.endsWith('/capabilities')) {
      const workspaceId = data.find(row => path === env + '/workspaces/' + row.id + '/capabilities')?.id ?? null
      const ids = workspaceId ? ['services.list'] : ['workspaces.list', 'workspaces.create', 'workspaces.delete', 'ca_certificates.list']
      return respond({ revision: '1', scope: { environment: 'dev', workspaceId }, limitations: [], operations: ids.map(id => ({ id })) })
    }
    if (path === env + '/admin/ca_certificates') return respond({ data: [] })
    for (const row of data) {
      const base = env + '/workspaces/' + row.id + '/admin'
      if (path === base) return respond({ version: '3.9.5', edition: 'enterprise', configuration: { database: 'postgres' } })
      if (path === base + '/services') return respond({ data: [{ id: 'same', name: 'same', host: row.name + '.example.com', protocol: 'http', port: 80, enabled: true }] })
    }
    throw Error(path)
  })
  await page.goto(origin + '/dev/')
  await expect(page.getByRole('button', { name: 'Delete' })).toHaveCount(1)
  await expect(page.getByText('Global CA certificates')).toBeVisible()
  await page.getByPlaceholder('team-name').fill('new')
  await page.getByRole('button', { name: 'Create workspace' }).click()
  await page.getByRole('button', { name: 'Confirm changes' }).click()
  await expect.poll(() => created).toBeTruthy()
  const select = page.getByLabel('Workspace', { exact: true })
  await select.focus()
  await expect(select).toBeFocused()
  await select.press('d')
  await page.waitForURL('**/' + first + '/')
  const other = await context.newPage()
  await other.goto(origin + '/dev/workspaces/' + second + '/services')
  await expect(other.getByText(/team\.example\.com/).first()).toBeVisible()
  await page.goto(origin + '/dev/workspaces/' + first + '/services')
  await expect(page.getByText(/default\.example\.com/).first()).toBeVisible()
  const height = await page.getByLabel('Environment', { exact: true }).evaluate(el => el.clientHeight)
  expect(await select.evaluate(el => el.clientHeight)).toBe(height)
  await select.selectOption(second)
  await page.waitForURL('**/' + second + '/')
  await page.goBack()
  await expect(select).toHaveValue(first)
  await expect(other.getByLabel('Workspace', { exact: true })).toHaveValue(second)
})
