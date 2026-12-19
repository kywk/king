import { expect, test } from '@playwright/test'

test('custom ID survives clearing username and binds the new rate limit to that Consumer', async ({ page }) => {
  const origin = process.env.KING_UI_URL ?? 'http://127.0.0.1:8080'
  const admin = '/api/environments/dev/admin'
  const id = '00000000-0000-4000-8000-000000000001'
  const actions = ['get', 'list', 'create', 'update', 'delete']
  const operations = actions.flatMap(action => [
    { id: 'consumers.' + action },
    { id: 'plugins.' + action, plugin: 'rate-limiting', scopes: ['consumer'] },
  ])
  let consumer: Record<string, unknown> | undefined
  let validated: Record<string, unknown>
  await page.route(origin + '/api/**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    switch (path) {
      case '/api/session':
        return route.fulfill({ json: { userId: 'test', displayName: 'Admin', role: 'Administrator', pageSize: 25, csrfToken: 'fixture' } })
      case '/api/environments':
        return route.fulfill({ json: { data: [{ slug: 'dev', displayName: 'DEV', isProduction: false, capabilities: ['consumers.write'] }] } })
      case '/api/environments/dev/capabilities':
        return route.fulfill({ json: { revision: '1', scope: { environment: 'dev', workspaceId: null }, limitations: [], operations } })
      case admin + '/':
      case admin:
        return route.fulfill({ json: { version: '3.9.5', edition: 'community', plugins: { available_on_server: { 'rate-limiting': true, cors: true } } } })
      case admin + '/schemas/consumers/validate':
        validated = request.postDataJSON()
        return route.fulfill({ status: 204 })
      case admin + '/schemas/plugins/rate-limiting':
        return route.fulfill({ json: { name: 'rate-limiting', fields: [
          { protocols: { type: 'set', elements: { type: 'string', one_of: ['http', 'https'] }, default: ['http', 'https'] } },
          { config: { type: 'record', fields: [{ minute: { type: 'number' } }, { policy: { type: 'string', default: 'local' } }] } },
        ] } })
      case admin + '/schemas/plugins/validate':
        validated = request.postDataJSON()
        return route.fulfill({ status: 204 })
      case admin + '/consumers/' + id + '/plugins':
        if (request.method() === 'POST') {
          expect(request.postDataJSON()).toEqual(validated)
          expect(validated).toMatchObject({ consumer: { id }, config: { minute: 60 } })
          return route.fulfill({ json: { ...request.postDataJSON(), id: 'plugin' } })
        }
        return route.fulfill({ json: { data: [], next: null } })
      case admin + '/consumers':
      case admin + '/consumers/external':
      case admin + '/consumers/' + id:
        if (request.method() === 'GET') {
          return route.fulfill({ json: path.endsWith('/consumers') ? { data: consumer ? [consumer] : [], next: null } : consumer })
        }
        expect(request.headers()['x-csrf-token']).toBe('fixture')
        if (request.method() === 'DELETE') {
          consumer = undefined
          return route.fulfill({ status: 204 })
        }
        expect(request.postDataJSON()).toEqual(validated)
        if (validated.username === 'taken') {
          return route.fulfill({ status: 409, json: { fields: { username: 'already exists' }, message: 'Conflict' } })
        }
        consumer = { ...validated, id }
        return route.fulfill({ json: consumer })
      default:
        return route.fulfill({ status: 404 })
    }
  })
  await page.goto(origin + '/dev/consumers')
  await page.locator('a[href$="/consumers/create"]').first().click()
  await page.getByTestId('consumer-form-username').fill('test')
  await page.getByTestId('consumer-form-custom-id').fill('external')
  await page.getByTestId('consumer-create-form-submit').click()
  await expect(page).toHaveURL(origin + '/dev/consumers/' + id)
  await page.getByTestId('header-edit-button').click()
  await expect(page.getByTestId('consumer-form-username')).toHaveValue('test')
  await page.getByTestId('consumer-form-username').fill('taken')
  await page.getByTestId('consumer-edit-form-submit').click()
  await expect(page.getByText('username already exists', { exact: true })).toBeVisible()
  await page.getByTestId('consumer-form-username').clear()
  await page.getByTestId('consumer-edit-form-submit').click()
  await expect(page).toHaveURL(origin + '/dev/consumers/' + id)
  expect(consumer!).toMatchObject({ username: null, custom_id: 'external' })
  await expect(page.getByRole('heading').filter({ hasText: 'external' }).first()).toBeVisible()
  await page.goto(origin + '/dev/consumers')
  const search = page.getByTestId('search-input')
  await search.fill('external')
  await Promise.all([
    page.waitForResponse(response => response.url().endsWith('/consumers/external')),
    search.press('Enter'),
  ])
  await page.locator('tbody tr').filter({ hasText: 'external' }).click()
  await expect(page).toHaveURL(origin + '/dev/consumers/' + id)
  await page.locator('.k-tabs').getByText('Plugins', { exact: true }).first().click()
  await page.locator('a[href*="/plugins/select"]').first().click()
  await expect(page).toHaveURL(origin + '/dev/plugins/select?consumerId=' + id)
  await expect(page.getByText('Rate Limiting', { exact: true }).first()).toBeVisible()
  await expect(page.getByText('CORS', { exact: true })).toHaveCount(0)
  await page.getByTestId('rate-limiting-card').click()
  await page.locator('#config-minute').fill('60')
  await page.getByTestId('plugin-create-form-submit').click()
  await expect(page).toHaveURL(origin + '/dev/consumers/' + id + '/plugins')
  await page.goto(origin + '/dev/consumers')
  const row = page.locator('tbody tr').filter({ hasText: 'external' })
  await row.getByTestId('row-actions-dropdown-trigger').click()
  await row.getByTestId('action-entity-delete').click()
  const modal = page.locator('.kong-ui-entity-delete-modal')
  await modal.getByTestId('confirmation-input').fill('external')
  await modal.getByTestId('modal-action-button').click()
  await expect(row).toHaveCount(0)
  expect(consumer).toBeUndefined()
})
