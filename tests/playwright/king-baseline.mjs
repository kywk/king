// B1 only. Serve the unmodified OSS dist in memory against the loopback F1 lab.
import { chromium, webkit, expect } from '@playwright/test'
import { mkdir, writeFile } from 'node:fs/promises'
import { resolve } from 'node:path'
import { randomUUID } from 'node:crypto'

const dist = resolve(process.argv[2] || 'dist')
const api = 'http://127.0.0.1:18001'
const fixture = await fetch(api + '/services/orders').then(r => r.json())

if (fixture.host !== 'dev.example.test' || fixture.id !== '11111111-1111-4111-8111-111111111111') {
  throw Error('Start the isolated F1 dev fixture first')
}

for (const engine of [chromium, webkit]) {
  const browser = await engine.launch()
  const dir = 'test-results/baseline/' + engine.name()
  const name = 'king-check-' + randomUUID()
  const requests = new Set()
  const heights = {}
  const origin = 'http://127.0.0.1:18100'

  try {
    await mkdir(dir, { recursive: true })
    const page = await browser.newPage({ viewport: { width: 1440, height: 960 } })

    page.setDefaultTimeout(10000)
    await page.route('**/*', async route => {
      const req = route.request()
      const url = new URL(req.url())

      if (url.origin === api) {
        const path = url.pathname.replace(/[a-f0-9-]{36}/gi, '{id}').replace(name, '{name}')
        requests.add(req.method() + ' ' + path)
        return route.continue()
      }
      if (url.origin !== origin) return route.abort()
      if (url.pathname === '/kconfig.js') {
        return route.fulfill({ contentType: 'application/javascript', body: 'window.K_CONFIG=' + JSON.stringify({ ADMIN_API_URL: api }) })
      }
      return route.fulfill({ path: dist + (req.isNavigationRequest() ? '/index.html' : url.pathname) })
    })
    const shot = async key => {
      await page.screenshot({ path: dir + '/' + key + '.png', animations: 'disabled' })
      heights[key] = await page.locator('input:visible,select:visible,button:visible').evaluateAll(nodes =>
        nodes.map(n => [n.dataset.testid || n.tagName, n.offsetHeight]))
    }

    await page.goto(origin + '/services')
    const next = page.getByTestId('next-button')
    await expect(next).toBeEnabled()
    await shot('services')
    await next.click()
    await expect(page.getByTestId('previous-button')).toBeEnabled()
    const search = page.getByPlaceholder('Filter by exact name or ID')
    await search.fill('orders')
    await search.press('Enter')
    await expect(page.locator('tbody')).toContainText('orders')
    await page.goto(origin + '/services/' + fixture.id + '/routes')
    await expect(page.locator('tbody')).toContainText('orders-api')
    await shot('routes')
    await page.goto(origin + '/plugins/basic-auth/create?serviceId=' + fixture.id)
    await page.locator('.vue-form-generator').waitFor()
    await shot('plugin')
    await page.getByTestId('form-actions').locator('.secondary').click()
    await expect(page).not.toHaveURL(/basic-auth\/create/)
    await page.goto(origin + '/services/create')
    await page.getByTestId('gateway-service-name-input').fill(name)
    const submit = page.getByTestId('service-create-form-submit')
    await expect(submit).toBeDisabled()
    await page.getByTestId('gateway-service-url-input').fill('https://example.test')
    await submit.click()
    await page.locator('.kong-ui-gateway-service-entity-config-card').waitFor()
    await writeFile(dir + '/observations.json', JSON.stringify({
      version: browser.version(), requests: [...requests].sort(), heights,
    }, null, 2))
    console.log(engine.name(), browser.version(), requests.size, 'request patterns')
  } finally {
    await browser.close()
    const cleanup = await fetch(api + '/services/' + name, { method: 'DELETE' })
    if (![204, 404].includes(cleanup.status)) throw Error('Failed to remove test service')
  }
}
