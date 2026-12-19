// Run against deploy/local/interactive, never against shared Gateways.
import { readFileSync, mkdirSync } from 'node:fs'
import { homedir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { randomUUID } from 'node:crypto'
import { chromium, webkit, expect } from '@playwright/test'

const origin = 'https://127.0.0.1:19444'
const gateways = { dev: 'http://127.0.0.1:19001', prod: 'http://127.0.0.1:29001' }
const accounts = JSON.parse(readFileSync(join(homedir(), '.local/state/king-local/accounts.json'), 'utf8')).king
const resultDir = new URL('../../test-results/king-ldap/', import.meta.url)
mkdirSync(resultDir, { recursive: true })

async function loginForm(page, username, password, path = '/dev/services') {
  await page.goto(path)
  await page.getByText('Sign in with SSO').click()
  await page.locator('#username').fill(username)
  await page.locator('#password').fill(password)
}

async function login(page, username, expected = 302, path) {
  await loginForm(page, username, accounts[username], path)
  const [callback] = await Promise.all([
    page.waitForResponse(res => new URL(res.url()).pathname === '/auth/callback'),
    page.locator('#kc-login').click(),
  ])
  expect(callback.status()).toBe(expected)
}

async function identityChecks(browser) {
  for (const user of ['king-guest', 'king-dev']) {
    console.log('Checking LDAP identity', user)
    const context = await browser.newContext({ baseURL: origin, ignoreHTTPSErrors: true })
    try {
      const page = await context.newPage()
      expect((await context.request.get('/api/session')).status()).toBe(401)
      if (user === 'king-guest') {
        await loginForm(page, user, 'invalid-local-password')
        await page.locator('#kc-login').click()
        await expect(page.getByText('Invalid username or password.', { exact: true })).toBeVisible()
        expect((await context.request.get('/api/session')).status()).toBe(401)
        await login(page, user, 403)
        expect((await context.request.get('/api/session')).status()).toBe(401)
      } else {
        await login(page, user)
        await expect(page.getByLabel('Environment')).toHaveValue('dev')
        const { data } = await context.request.get('/api/environments').then(r => r.json())
        expect(data.map(env => env.slug)).toEqual(['dev'])
        expect((await context.request.get('/api/environments/prod/admin/services')).status()).toBe(403)
      }
    } finally {
      await context.close()
    }
  }
}

async function submit(page, button, slug, method, id) {
  const [response] = await Promise.all([
    page.waitForResponse(res => res.request().method() === method &&
      new URL(res.url()).pathname.startsWith(`/api/environments/${slug}/admin/`) && !res.url().includes('/schemas/')),
    (async () => {
      await button.click()
      if (slug === 'prod') {
        const dialog = page.getByRole('dialog', { name: 'Review production changes' })
        await expect(dialog).toBeVisible()
        if (method === 'DELETE') {
          const confirm = dialog.getByRole('button', { name: 'Delete' })
          await dialog.locator('input').fill('incorrect-id')
          await expect(confirm).toBeDisabled()
          await dialog.locator('input').fill(id)
          await confirm.click()
        } else {
          await dialog.getByRole('button', { name: 'Confirm changes' }).click()
        }
      }
    })(),
  ])
  expect(response.status()).toBe({ POST: 201, PATCH: 200, DELETE: 204 }[method])
  return method === 'DELETE' ? null : response.json()
}

async function removeRow(page, slug, label, id) {
  const row = page.locator('tbody tr').filter({ hasText: label })
  await expect(row).toHaveCount(1)
  await row.getByTestId('row-actions-dropdown-trigger').click()
  await row.getByTestId('dropdown-list').getByTestId('action-entity-delete').click()
  const modal = page.locator('.kong-ui-entity-delete-modal .modal-container')
  await expect(modal).toBeVisible()
  const prompt = modal.locator('.prompt-confirmation-text span')
  if (await prompt.isVisible()) {
    await modal.getByTestId('confirmation-input').fill((await prompt.textContent()).slice(1, -1))
  }
  await submit(page, modal.getByTestId('modal-action-button'), slug, 'DELETE', id)
}

async function removeService(page, slug, name, id) {
  await page.goto(`/${slug}/services`)
  const filter = page.locator('.kong-ui-entity-filter-input')
  await filter.click()
  await filter.locator('input').fill(name)
  await removeRow(page, slug, name, id)
}

async function readGateway(slug, path, status = 200) {
  const response = await fetch(gateways[slug] + path)
  expect(response.status, `${slug} Admin API ${path}`).toBe(status)
  return response.json()
}

async function cleanUp(context, slug, paths) {
  const { csrfToken } = await context.request.get('/api/session').then(r => r.json())
  for (const path of paths.reverse()) {
    if ((await fetch(gateways[slug] + path)).status === 404) continue
    const headers = { Origin: origin, 'X-CSRF-Token': csrfToken }
    if (slug === 'prod') {
      const preview = await context.request.post(`/api/environments/${slug}/previews`, {
        headers, data: { method: 'DELETE', path },
      })
      expect(preview.status()).toBe(200)
      const proof = await preview.json()
      headers['X-King-Preview'] = proof.previewId
      headers['X-King-Delete-Target'] = proof.deleteTarget
    }
    expect((await context.request.delete(`/api/environments/${slug}/admin${path}`, { headers })).status()).toBe(204)
  }
}

const basicAuth = '/dev/plugins/basic-auth/create'
const globalScope = page => page.locator('.selection-group .Global-check')

async function checkInvalidScopes(page, paths) {
  const writes = []
  const collect = req => {
    if (req.method() !== 'GET' && new URL(req.url()).pathname.startsWith('/api/environments/')) {
      writes.push(req.url())
    }
  }
  page.on('request', collect)
  try {
    for (const path of paths) {
      await page.goto(path)
      await expect(page.getByRole('alert').filter({ hasText: 'Unable to verify scope' })).toBeVisible()
      await expect(page.locator('.vue-form-generator, [data-testid="route-create-form-submit"]')).toHaveCount(0)
    }
    expect(writes).toEqual([])
  } finally {
    page.off('request', collect)
  }
}

async function createScopedPlugin(page, kind, id, created) {
  const path = `${basicAuth}?${kind}Id=${id}`
  const context = await page.context().browser().newContext({ baseURL: origin, ignoreHTTPSErrors: true })
  try {
    const fresh = await context.newPage()
    const checkForm = async target => {
      await expect(target).toHaveURL(origin + path)
      await expect(target.getByTestId('form-actions')).toBeVisible()
      await expect(globalScope(target)).toBeHidden()
    }
    await page.goto(path)
    await checkForm(page)
    await fresh.goto(`${path}&${kind}Id=${id}`)
    await expect(fresh.getByRole('alert')).toContainText('Invalid scope')
    await expect(fresh.getByText('Sign in with SSO')).toHaveCount(0)
    await login(fresh, 'king-admin', 302, path)
    await checkForm(fresh)

    // Simulate King session expiry with a still valid IdP session.
    await context.clearCookies({ name: '__Host-king_session' })
    await fresh.reload()
    await fresh.getByText('Sign in with SSO').click()
    await checkForm(fresh)
    const plugin = await submit(fresh, fresh.locator('[data-testid="form-actions"] .primary'), 'dev', 'POST')
    created.push('/plugins/' + plugin.id)
    expect(await readGateway('dev', '/plugins/' + plugin.id)).toMatchObject({
      name: 'basic-auth', [kind]: { id }, enabled: true,
    })
    return plugin
  } finally {
    await context.close()
  }
}

async function checkGateway(page, slug, browserName) {
  console.log('Checking Gateway forms', browserName, slug)
  const name = `king-ldap-${randomUUID().slice(0, 8)}`
  const context = page.context()
  const created = []
  try {
    await page.goto(`/${slug}/services/create`)
    await page.getByTestId('gateway-service-name-input').fill(name)
    await page.getByTestId('gateway-service-url-input').fill('http://echo:80')
    const service = await submit(page, page.getByTestId('service-create-form-submit'), slug, 'POST')
    created.push('/services/' + service.id)
    expect(await readGateway(slug, created[0])).toMatchObject({ name, host: 'echo', port: 80 })
    await readGateway(slug === 'dev' ? 'prod' : 'dev', '/services/' + name, 404)

    if (slug === 'prod') {
      await removeService(page, slug, name, service.id)
      await readGateway(slug, created[0], 404)
      return
    }

    const updatedName = name + '-edited'
    await page.goto(`/dev/services/${service.id}/edit`)
    await page.getByTestId('gateway-service-name-input').fill(updatedName)
    await submit(page, page.getByTestId('service-edit-form-submit'), slug, 'PATCH')
    expect(await readGateway(slug, created[0])).toMatchObject({ name: updatedName })

    await page.goto(`/dev/routes/create?serviceId=${service.id}`)
    await page.getByTestId('route-form-name').fill(name)
    const path = '/' + name
    const routePath = page.getByTestId('route-form-paths-input-1')
    if (!(await routePath.isVisible())) await page.getByTestId('routing-rule-paths').click()
    await routePath.fill(path)
    await page.getByTestId('add-paths').last().click()
    const route = await submit(page, page.getByTestId('route-create-form-submit'), slug, 'POST')
    created.push('/routes/' + route.id)
    expect(await readGateway(slug, created[1])).toMatchObject({ service: { id: service.id }, paths: [path] })
    const proxy = 'http://127.0.0.1:19000' + path
    await expect.poll(async () => (await fetch(proxy)).status, { timeout: 20000 }).toBe(200)
    expect(await fetch(proxy).then(r => r.json())).toEqual({ upstream: 'king-local' })

    await checkInvalidScopes(page, [
      `${basicAuth}?routeId=${route.id}&routeId=${route.id}`,
      `${basicAuth}?routeId=${route.id}&serviceId=${service.id}`,
      `${basicAuth}?serviceId=`,
      `/prod/plugins/basic-auth/create?serviceId=${service.id}`,
      `/dev/plugins/select?routeId=${randomUUID()}`,
      `/dev/routes/create?routeId=${route.id}`,
    ])
    await page.goto(basicAuth)
    await expect(globalScope(page)).toBeVisible()
    await expect(globalScope(page).getByRole('radio')).toBeChecked()
    const servicePlugin = await createScopedPlugin(page, 'service', service.id, created)
    await page.goto(`/dev/services/${service.id}/plugins`)
    await removeRow(page, slug, 'Basic Authentication', servicePlugin.id)
    await readGateway(slug, '/plugins/' + servicePlugin.id, 404)

    const plugin = await createScopedPlugin(page, 'route', route.id, created)
    await expect.poll(async () => (await fetch(proxy)).status, { timeout: 20000 }).toBe(401)

    await page.goto(`/dev/routes/${route.id}/plugins`)
    await expect(page.locator('tbody')).toContainText('Basic Authentication')
    await page.screenshot({ path: fileURLToPath(new URL(`${browserName}-plugin.png`, resultDir)) })
    await removeRow(page, slug, 'Basic Authentication', plugin.id)
    await readGateway(slug, '/plugins/' + plugin.id, 404)
    await expect.poll(async () => (await fetch(proxy)).status, { timeout: 20000 }).toBe(200)
    await page.goto(`/dev/services/${service.id}/routes`)
    await removeRow(page, slug, name, route.id)
    await readGateway(slug, created[1], 404)
    await checkInvalidScopes(page, [`${basicAuth}?routeId=${route.id}`])
    await removeService(page, slug, updatedName, service.id)
    await readGateway(slug, created[0], 404)
  } finally {
    await cleanUp(context, slug, created)
  }
}

async function run(engine) {
  const browser = await engine.launch(engine === chromium && process.env.KING_SMOKE_CHROME === '1' ? { channel: 'chrome' } : {})
  try {
    await identityChecks(browser)
    const context = await browser.newContext({ baseURL: origin, ignoreHTTPSErrors: true, viewport: { width: 1440, height: 960 } })
    const page = await context.newPage()
    const bypasses = []
    page.on('request', req => {
      if (Object.values(gateways).includes(new URL(req.url()).origin)) bypasses.push(new URL(req.url()).pathname)
    })
    console.log('Checking LDAP identity king-admin')
    const consumerId = '33333333-3333-4333-8333-333333333333'
    const consumerPlugins = `/dev/consumers/${consumerId}/plugins`
    await login(page, 'king-admin', 302, consumerPlugins)
    await expect(page).toHaveURL(origin + consumerPlugins)
    await expect(page.locator('body')).toContainText('alice')
    await page.locator('a[href*="/plugins/select"]').first().click()
    await expect(page).toHaveURL(`${origin}/dev/plugins/select?consumerId=${consumerId}`)
    await expect(page.getByTestId('rate-limiting-card')).toBeVisible()
    await expect(page.getByText('CORS', { exact: true })).toHaveCount(0)
    await page.goto(`/dev/plugins/cors/create?consumerId=${consumerId}`)
    await expect(page.getByText('404', { exact: true })).toBeVisible()
    await page.goto('/dev/services')
    await expect(page.locator('tbody')).toContainText('orders')
    const controls = page.locator('.session-controls select, .session-controls button')
    await expect(controls).toHaveCount(3)
    expect(await controls.evaluateAll(items => items.map(item => item.offsetHeight))).toEqual([32, 32, 32])
    await page.setViewportSize({ width: 390, height: 760 })
    const account = page.getByRole('button', { name: 'Account', exact: true })
    await account.press('Enter')
    await expect(page.getByLabel('Rows per page')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByLabel('Rows per page')).toBeHidden()
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
    await page.setViewportSize({ width: 1440, height: 960 })
    await expect(page.getByLabel('Environment')).toHaveValue('dev')
    for (const slug of ['dev', 'prod']) {
      await page.goto(`/${slug}/services/11111111-1111-4111-8111-111111111111`)
      await expect(page.locator('body')).toContainText(`${slug}.example.test`)
      await expect(page.getByLabel('Environment')).toHaveValue(slug)
    }
    await checkGateway(page, 'dev', engine.name())
    await checkGateway(page, 'prod', engine.name())
    expect(bypasses).toEqual([])
    await page.goto('/dev/services')
    await expect(page.getByLabel('Environment')).toHaveValue('dev')
    await expect(page.locator('tbody')).toContainText('orders')
    await page.screenshot({ path: fileURLToPath(new URL(`${engine.name()}-services.png`, resultDir)) })
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page.getByText('Sign in with SSO')).toBeVisible()
    expect((await context.request.get('/api/session')).status()).toBe(401)
    console.log(`${engine.name()}: LDAP login, denial, DEV/PROD isolation, UI service/route/plugin changes, Kong proxy, production confirmation and logout passed`)
  } finally {
    await browser.close()
  }
}

try {
  const engine = process.argv[2]
  const browsers = [chromium, webkit].filter(item => !engine || item.name() === engine)
  if (!browsers.length) throw new Error('Choose chromium or webkit, or omit the browser name.')
  for (const browser of browsers) await run(browser)
} catch (error) {
  let message = String(error)
  for (const password of Object.values(accounts)) message = message.replaceAll(password, '<redacted>')
  console.error(message.replace(/([?&](?:code|state|session_state)=)[^&\s"']+/g, '$1<redacted>'))
  process.exitCode = 1
}
