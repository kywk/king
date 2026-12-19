import { randomUUID } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { preview } from 'vite'
import { chromium, webkit, expect, request } from '@playwright/test'

const stage = process.argv[2]
const origin = 'https://127.0.0.1:19443'
const path = process.env.KING_TEST_DIR
const target = 'http://127.0.0.1:19191'
const server = await preview({
  configFile: false,
  preview: {
    host: '127.0.0.1', port: 19443, strictPort: true,
    https: { key: readFileSync(path + '/key'), cert: readFileSync(path + '/cert') },
    proxy: { '/auth/': target, '/api/': target },
  },
})

async function authenticate(client, replay = false) {
  const login = await client.get('/auth/login?returnTo=/dev/services', { maxRedirects: 0 })
  expect(login.status()).toBe(302)
  const authorize = await client.get(login.headers().location, { maxRedirects: 0 })
  const callback = authorize.headers().location
  const finish = await client.get(callback, { maxRedirects: 0 })
  expect(finish.status()).toBe(302)
  const session = await client.get('/api/session')
  expect(session.status()).toBe(200)
  const { csrfToken, role } = await session.json()
  expect(role).toBe('Administrator')
  if (replay) expect((await client.get(callback, { maxRedirects: 0 })).status()).toBe(400)
  return { Origin: origin, 'X-CSRF-Token': csrfToken }
}

async function checkChanges(client, headers) {
  const base = '/api/environments/prod'
  const path = '/services/orders'
  const apply = async (method, path, body, expected) => {
    const preview = await client.post(base + '/previews', { headers, data: { method, path, body } })
    expect(preview.status(), 'preview ' + path).toBe(200)
    const proof = await preview.json()
    expect(JSON.stringify(proof)).not.toContain('demo-sensitive-value')
    const h = { ...headers, 'X-King-Preview': proof.previewId }
    if (method === 'DELETE') {
      expect(proof.deleteTarget).toBeTruthy()
      h['X-King-Delete-Target'] = proof.deleteTarget
    }
    const response = await client.fetch(base + '/admin' + path, { method, headers: h, data: body })
    expect(response.status(), method + ' ' + path).toBe(expected)
    if (method === 'PATCH' && path.startsWith('/plugins/')) {
      const replay = await client.patch(base + '/admin' + path, { headers: h, data: body })
      expect(replay.status()).toBe(409)
    }
    return expected === 204 ? null : response.json()
  }
  const unconfirmed = await client.patch(base + '/admin' + path, { headers, data: { retries: 3 } })
  expect(unconfirmed.status()).toBe(428)
  const available = await client.get(base + '/admin/plugins/enabled').then(r => r.json())
  expect(available.enabled_plugins).toEqual([
    'acl', 'basic-auth', 'bot-detection', 'correlation-id', 'cors', 'hmac-auth', 'jwt',
    'key-auth', 'king-demo', 'oauth2', 'rate-limiting', 'request-size-limiting',
  ])
  const cors = await apply('POST', path + '/plugins', { name: 'cors', config: {
    origins: ['https://portal.example.test'], methods: ['GET'], credentials: false,
  } }, 201)
  try {
    const reread = await client.get(base + '/admin/plugins/' + cors.id).then(r => r.json())
    expect(reread.config).toMatchObject({ origins: ['https://portal.example.test'], methods: ['GET'], credentials: false })
  } finally {
    await apply('DELETE', '/plugins/' + cors.id, undefined, 204)
  }
  const plugin = await apply('POST', path + '/plugins', { name: 'king-demo', config: {
    message: 'original', labels: ['blue', 'green'], token: 'demo-sensitive-value',
  } }, 201)
  const instance = '/plugins/' + plugin.id
  try {
    const edited = await apply('PATCH', instance, { config: { message: 'edited' } }, 200)
    expect(edited.config).toEqual({ message: 'edited', labels: ['blue', 'green'] })
    const reread = await client.get(base + '/admin' + instance)
    expect((await reread.json()).config).toEqual(edited.config)
    const raw = await fetch('http://127.0.0.1:28001' + instance).then(r => r.json())
    expect(raw.config.token === 'demo-sensitive-value').toBe(true)
  } finally {
    await apply('DELETE', instance, undefined, 204)
  }
  const service = await apply('POST', '/services', { name: 'king-test', host: 'test.example.test' }, 201)
  const servicePath = '/services/' + service.id
  try {
    const updated = await apply('PATCH', servicePath, { retries: 2 }, 200)
    expect(updated.retries).toBe(2)
    const route = await apply('POST', servicePath + '/routes', { name: 'king-route', paths: ['/king'] }, 201)
    const routePath = '/routes/' + route.id
    try {
      expect(route.service.id).toBe(service.id)
      const changed = await apply('PATCH', routePath, { paths: ['/king-edited'] }, 200)
      expect(changed.paths).toEqual(['/king-edited'])
      const auth = await apply('POST', routePath + '/plugins', { name: 'basic-auth' }, 201)
      try {
        expect(auth.route.id).toBe(route.id)
      } finally {
        await apply('DELETE', '/plugins/' + auth.id, undefined, 204)
      }
    } finally {
      await apply('DELETE', routePath, undefined, 204)
    }
  } finally {
    await apply('DELETE', servicePath, undefined, 204)
  }
  console.log('B4–B5: service, route, scoped plugins, preview replay, redaction and deletion passed')
}

async function checkSession() {
  const client = await request.newContext({ baseURL: origin, ignoreHTTPSErrors: true })
  try {
    expect((await client.get('/api/session')).status()).toBe(401)
    const headers = await authenticate(client, true)
    const envs = await client.get('/api/environments').then(r => r.json())
    expect(envs.data.map(e => e.slug).sort()).toEqual(['dev', 'prod'])
    expect(JSON.stringify(envs)).not.toContain('KING_SECRET')
    const data = { pageSize: 50 }
    expect((await client.patch('/api/preferences', { data })).status()).toBe(403)
    expect((await client.patch('/api/preferences', { headers, data })).status()).toBe(204)
    expect((await client.get('/api/session').then(r => r.json())).pageSize).toBe(50)
    if (stage === 'all') {
      const dev = envs.data.find(e => e.slug === 'dev')
      expect(dev.capabilities.filter(c => c.endsWith('.write')).sort()).toEqual(['routes.write', 'services.write'])
      const denied = await client.post('/api/environments/dev/admin/services/orders/plugins', {
        headers, data: { name: 'basic-auth' },
      })
      expect(denied.status()).toBe(403)
      await checkChanges(client, headers)
    }
    if (stage === 'read') {
      const denied = await client.patch('/api/environments/dev/admin/services/orders', { headers, data: { retries: 2 } })
      expect(denied.status()).toBe(403)
    }
    expect((await client.post('/auth/logout', { headers })).status()).toBe(204)
    expect((await client.get('/api/session')).status()).toBe(401)
    console.log('B2: login, replay, directory, CSRF, preferences and logout passed')
  } finally {
    await client.dispose()
  }
}

async function checkForms(page) {
  const base = '/api/environments/dev/admin'
  const client = page.context().request
  const headers = { Origin: origin, 'X-CSRF-Token': (await client.get('/api/session').then(r => r.json())).csrfToken }
  async function submit(button, method) {
    const [response] = await Promise.all([
      page.waitForResponse(res => res.request().method() === method &&
        new URL(res.url()).pathname.startsWith(base + '/') && !res.url().includes('/schemas/'), { timeout: 7000 }),
      page.getByTestId(button).click({ timeout: 5000 }),
    ])
    expect(response.status(), button).toBe(method === 'POST' ? 201 : 200)
    return response.json()
  }
  await page.goto('/dev/services/create')
  await page.getByTestId('gateway-service-name-input').fill('king-form-test')
  await page.getByTestId('gateway-service-url-input').fill('https://example.test:9443/original')
  const service = await submit('service-create-form-submit', 'POST')
  try {
    expect(service).toMatchObject({ host: 'example.test', port: 9443, path: '/original' })
    await page.goto('/dev/services/' + service.id + '/edit')
    await page.getByTestId('gateway-service-name-input').fill('king-form-edit')
    await submit('service-edit-form-submit', 'PATCH')
    expect(await client.get(base + '/services/' + service.id).then(r => r.json())).toMatchObject({
      name: 'king-form-edit', port: 9443, path: '/original',
    })
    await page.goto('/dev/routes/create?serviceId=' + service.id)
    await page.getByTestId('route-form-name').fill('king-form-route')
    await page.getByTestId('routing-rule-methods').click()
    await page.locator('.routing-rule-input .methods-input').filter({ hasText: 'GET' }).locator('.k-input-switch').click()
    const route = await submit('route-create-form-submit', 'POST')
    try {
      expect(route.service.id).toBe(service.id)
      expect(route.methods).toEqual(['GET'])
    } finally {
      expect((await client.delete(base + '/routes/' + route.id, { headers })).status()).toBe(204)
    }
  } finally {
    expect((await client.delete(base + '/services/' + service.id, { headers })).status()).toBe(204)
  }
}

async function checkKeySetDetail(page) {
  // Keep fixture writes outside the BFF audit trail.
  const admin = 'http://127.0.0.1:18001/key-sets'
  const name = 'king-f1-' + randomUUID()
  const created = await fetch(admin, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }),
  })
  expect(created.status).toBe(201)
  const { id } = await created.json()
  try {
    const route = '/dev/key-sets/' + id
    const [detail] = await Promise.all([
      page.waitForResponse(res => res.request().method() === 'GET' &&
        res.url().split('?')[0] === origin + '/api/environments/dev/admin/key-sets/' + id),
      page.goto(route),
    ])
    expect(detail.status()).toBe(200)
    await expect(page.locator('body')).toContainText(name, { useInnerText: true })
    await expect(page.locator('body')).toContainText(id, { useInnerText: true })
    expect(new URL(page.url()).pathname).toBe(route)
  } finally {
    expect((await fetch(admin + '/' + id, { method: 'DELETE' })).status).toBe(204)
  }
}

async function checkBrowser(engine) {
  const browser = await engine.launch(engine === chromium && process.env.KING_SMOKE_CHROME === '1' ? { channel: 'chrome' } : {})
  try {
    const context = await browser.newContext({ baseURL: origin, ignoreHTTPSErrors: true, viewport: { width: 1440, height: 960 } })

    const dev = await context.newPage()
    const prod = await context.newPage()
    const unexpected = []
    prod.setDefaultTimeout(7000)
    prod.on('response', res => {
      if (res.status() >= 400) console.log('HTTP', res.status(), new URL(res.url()).pathname)
    })
    prod.on('pageerror', err => console.log('Page error', err.name))
    for (const [page, slug] of [[dev, 'dev'], [prod, 'prod']]) {
      page.on('request', req => {
        const url = new URL(req.url())
        if (url.port === '18001' || url.port === '28001' ||
          (url.pathname.startsWith('/api/environments/') && !url.pathname.startsWith('/api/environments/' + slug + '/'))) {
          unexpected.push([slug, url.pathname])
        }
      })
    }
    const id = '11111111-1111-4111-8111-111111111111'
    await dev.goto('/dev/services/' + id)
    await dev.getByText('Sign in with SSO').click({ timeout: 7000 })
    await expect(dev.getByLabel('Environment')).toHaveValue('dev', { timeout: 8000 })
    await prod.goto('/prod/services/' + id)
    for (const [page, slug] of [[dev, 'dev'], [prod, 'prod']]) {
      await expect(page.locator('body')).toContainText(slug + '.example.test', { timeout: 10000 })
      await expect(page.getByLabel('Environment')).toHaveValue(slug)
      const heights = await page.locator('.session-controls select, .session-controls button').evaluateAll(nodes =>
        nodes.map(node => node.getBoundingClientRect().height))
      expect(heights).toHaveLength(3)
      expect(new Set(heights).size).toBe(1)
      console.log(engine.name(), slug, heights)
    }
    await context.request.patch('/api/preferences', { headers: { Origin: origin,
      'X-CSRF-Token': (await context.request.get('/api/session').then(r => r.json())).csrfToken }, data: { pageSize: 50 } })
    await dev.goto('/dev/services')
    await expect(dev.locator('tbody tr')).toHaveCount(50)
    await dev.getByLabel('Rows per page').selectOption('25')
    await expect(dev.locator('tbody tr')).toHaveCount(25)
    await dev.getByTestId('next-button').click()
    await expect(dev.getByTestId('previous-button')).toBeEnabled()
    await dev.goto('/dev/consumers')
    await expect(dev.locator('tbody')).toContainText('alice')
    await dev.goto('/dev/consumers/33333333-3333-4333-8333-333333333333')
    await expect(dev.locator('body')).toContainText('alice')
    if (stage === 'all') await checkKeySetDetail(dev)
    await dev.goto('/dev/consumers/create')
    await expect(dev.getByText('404', { exact: true })).toBeVisible()
    if (engine === chromium && ['all', 'browser'].includes(stage)) await checkForms(dev)
    await prod.goto('/prod/status')
    await expect(prod.locator('body')).toContainText('Reachable')
    await prod.goto('/prod/king-demo/info')
    await expect(prod.locator('body')).toContainText('1.0.0')
    if (stage === 'all' || stage === 'browser') {
      await prod.goto('/prod/plugins/select')
      await expect(prod.getByText('CORS', { exact: true }).first()).toBeVisible()
      await expect(prod.getByText('Key Authentication', { exact: true }).first()).toBeVisible()
      await expect(prod.getByText('HTTP Log', { exact: true })).toHaveCount(0)
      await prod.goto('/prod/plugins/http-log/create')
      await expect(prod.getByText('404', { exact: true })).toBeVisible()
      await prod.goto('/prod/plugins/king-demo/create?serviceId=' + id)
      await prod.getByText('View Advanced Parameters', { exact: true }).click()
      await expect(prod.locator('#config-message')).toBeVisible()
      await prod.goto('/prod/services/create')
      await prod.getByTestId('gateway-service-name-input').fill('king-cancel')
      await prod.getByTestId('gateway-service-url-input').fill('https://example.test')
      await prod.getByTestId('service-create-form-submit').click()
      await prod.locator('dialog').getByText('Cancel', { exact: true }).click()
      expect((await context.request.get('/api/environments/prod/admin/services/king-cancel')).status()).toBe(404)
    }
    expect(unexpected).toEqual([])
    await dev.getByLabel('Environment').selectOption('prod')
    await expect(dev.getByLabel('Environment')).toHaveValue('prod')
  } finally {
    await browser.close()
  }
}

try {
  if (stage !== 'browser') await checkSession()
  if (stage !== 'auth') {
    for (const engine of [chromium, webkit]) await checkBrowser(engine)
  }
} finally {
  server.httpServer.closeAllConnections()
  server.httpServer.close()
}
