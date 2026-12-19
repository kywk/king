import { expect, test } from '@playwright/test'
import { omitRateLimitingDefaults } from './rate-limiting'

test('local and cluster omit only Kong Redis defaults', () => {
  for (const policy of ['local', 'cluster']) {
    const config = { policy, minute: 60, redis_port: 6379, redis: {
      port: 6379, timeout: 2000, database: 0, ssl: false, ssl_verify: false,
      host: null, username: null, password: null, server_name: null,
    } }
    omitRateLimitingDefaults(config)
    expect(config).toEqual({ policy, minute: 60 })
  }
})

test('custom, unknown or malformed Redis settings block submission', () => {
  for (const redis of [{ port: '6379' }, { future: null }, { host: 'custom' }, { ssl: true }, [], false]) {
    expect(() => omitRateLimitingDefaults({ policy: 'local', redis })).toThrow(/Redis/)
  }
  const config = { policy: 'redis', redis: { port: 6379 } }
  omitRateLimitingDefaults(config)
  expect(config.redis).toEqual({ port: 6379 })
})
