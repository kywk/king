import { expect, test } from '@playwright/test'

test('unnamed Service keeps the URL and TLS references when reopened', async ({ page }) => {
  const origin = process.env.KING_UI_URL ?? 'http://127.0.0.1:8080'
  const admin = '/api/environments/dev/admin'
  const id = '00000000-0000-4000-8000-000000000001'
  const namedId = '00000000-0000-4000-8000-000000000004'
  const client = '00000000-0000-4000-8000-000000000002'
  const ca = '00000000-0000-4000-8000-000000000003'
  let service: { id: string, enabled: boolean, name: string | null }
  let validated: Record<string, unknown>
  await page.route(origin + '/api/**', async route => {
    const request = route.request()
    switch (new URL(request.url()).pathname) {
      case '/api/session':
        return route.fulfill({ json: { userId: 'test', displayName: 'Admin', role: 'Administrator', pageSize: 25, csrfToken: 'fixture' } })
      case '/api/environments':
        return route.fulfill({ json: { data: [{ slug: 'dev', displayName: 'DEV', isProduction: false, capabilities: ['services.write'] }] } })
      case '/api/environments/dev/capabilities':
        return route.fulfill({ json: { revision: '1', scope: { environment: 'dev', workspaceId: null }, limitations: [],
          operations: ['get', 'list', 'create', 'update', 'delete'].map(action => ({ id: 'services.' + action })) } })
      case admin:
        return route.fulfill({ json: { version: '3.9.5', edition: 'community', configuration: { database: 'postgres' } } })
      case admin + '/schemas/services/validate':
        validated = request.postDataJSON()
        return route.fulfill({ status: 204 })
      case admin + '/services':
        if (request.method() === 'GET') {
          expect(new URL(request.url()).searchParams.get('size')).toBe('25')
          return route.fulfill({ json: { data: service ? [service] : [], next: null } })
        }
        expect(request.postDataJSON()).toEqual(validated)
        service = { ...request.postDataJSON(), id: validated.name ? namedId : id, enabled: true }
        return route.fulfill({ status: 201, json: service })
      case admin + '/services/' + namedId:
      case admin + '/services/' + id:
        if (request.method() === 'DELETE') {
          return route.fulfill({ status: 409, json: { kingCode: 'UPSTREAM_ERROR', message: 'Conflict' } })
        }
        if (request.method() === 'PATCH') {
          expect(request.postDataJSON()).toEqual({ enabled: !service.enabled })
          service.enabled = !service.enabled
        }
        return route.fulfill({ json: service })
      default:
        throw new Error(request.url())
    }
  })

  await page.goto(origin + '/dev/')
  await expect(page.getByText('postgres')).toBeVisible()
  await expect(page.getByText('Hidden by policy')).toHaveCount(10)
  await page.goto(origin + '/dev/services')
  await page.locator('a[href$="/services/create"]').first().click()
  await page.getByTestId('gateway-service-url-input').fill('https://example.test:8443/v1')
  await page.getByTestId('collapse-trigger-content').click()
  await page.getByTestId('gateway-service-clientCert-input').fill(client)
  await page.getByTestId('gateway-service-ca-certs-input').fill(' ' + ca)
  await page.getByTestId('service-create-form-submit').click()
  await expect(page).toHaveURL(origin + '/dev/services/' + id)
  expect(service!).toMatchObject({ name: null, protocol: 'https', host: 'example.test', port: 8443, path: '/v1', client_certificate: { id: client }, ca_certificates: [ca] })
  await page.goto(origin + '/dev/services/' + id + '/edit')
  await expect(page.getByTestId('gateway-service-port-input')).toHaveValue('8443')
  await expect(page.getByTestId('gateway-service-path-input')).toHaveValue('/v1')
  await page.getByTestId('collapse-trigger-content').click()
  await expect(page.getByTestId('gateway-service-clientCert-input')).toHaveValue(client)
  await expect(page.getByTestId('gateway-service-ca-certs-input')).toHaveValue(ca)
  await page.goto(origin + '/dev/services')
  for (const enabled of [false, true]) {
    await page.getByTestId('enabled').locator('.switch-control').click()
    await page.getByTestId('modal-action-button').click()
    await expect(page.getByTestId('enabled').locator('input')).toBeChecked({ checked: enabled })
    expect(service!.enabled).toBe(enabled)
  }

  await page.goto(origin + '/dev/services/' + id)
  await page.getByRole('link', { name: 'New Gateway Service' }).click()
  await page.getByTestId('gateway-service-name-input').fill('orders')
  await page.getByTestId('gateway-service-protocol-radio').click()
  await page.getByTestId('gateway-service-protocol-select').click()
  await page.getByTestId('select-item-tcp').click()
  await page.getByTestId('gateway-service-host-input').fill('orders.test')
  await page.getByTestId('gateway-service-port-input').fill('9000')
  await page.getByTestId('service-create-form-submit').click()
  await expect(page).toHaveURL(origin + '/dev/services/' + namedId)
  expect(service!).toMatchObject({ name: 'orders', protocol: 'tcp', port: 9000, path: null })

  await page.goto(origin + '/dev/services')
  const row = page.locator('tbody tr').filter({ hasText: 'orders' })
  await row.getByTestId('row-actions-dropdown-trigger').click()
  await row.getByTestId('action-entity-delete').click()
  const modal = page.locator('.kong-ui-entity-delete-modal')
  await modal.getByTestId('confirmation-input').fill('orders')
  await modal.getByTestId('modal-action-button').click()
  await expect(modal).toContainText('Conflict')
  await expect(row).toBeVisible()
})
