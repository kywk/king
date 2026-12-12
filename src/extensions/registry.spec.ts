import { expect, test } from '@playwright/test'
import { createMemoryHistory, createRouter } from 'vue-router'
import { createRegistry, registry } from './registry'
import { status } from './resources/status'
import { kingDemo } from './resources/king-demo'
import { demoPlugin } from './plugins/king-demo'

test('rejects duplicate resource keys, route names, paths and plugin types', () => {
  for (const conflict of [{ key: status.key }, { name: status.name }, { path: '/STATUS' as const }]) {
    expect(() => createRegistry([status, { ...kingDemo, ...conflict }], [])).toThrow(/Duplicate resource/)
  }
  expect(() => createRegistry([], [demoPlugin, demoPlugin])).toThrow(/Duplicate plugin/)
})

test('preserves official routes and rejects extensions shadowing dynamic paths', () => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { name: 'service-detail', path: '/services/:id', component: {} },
      { name: 'not-found', path: '/:pathMatch(.*)*', component: {} },
    ],
  })
  createRegistry([], []).install(router)
  const conflict = createRegistry([{ ...status, path: '/services/status' }], [])
  expect(() => conflict.install(router)).toThrow(/conflicts/)
  registry.install(router)
  expect(router.resolve('/services/status').name).toBe('service-detail')
  const hasStatus = (capability: string) => capability === 'status.read'
  expect(registry.canOpen(String(router.resolve('/status').name), hasStatus)).toBe(true)
  expect(registry.canOpen(String(router.resolve('/king-demo/info').name), hasStatus)).toBe(false)
})

test('projects only approved status fields and rejects incompatible demo data', async () => {
  const client = {
    get: async (url: string) => ({ data: url === 'status'
      ? { database: { reachable: false }, server: { total_requests: 0 }, extra: 'ignored' }
      : { name: 'king-demo', version: 'unknown' } }),
  } as Parameters<typeof status.read>[0]
  expect(await status.read(client)).toEqual({ Database: 'Unreachable', 'Total requests': 0 })
  await expect(kingDemo.read(client)).rejects.toThrow(/Invalid demo/)
})
