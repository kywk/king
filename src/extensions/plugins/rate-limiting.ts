// Kong 3.9.5 populates these even for counters that don't use Redis.
const defaults: Record<string, unknown> = {
  port: 6379, timeout: 2000, database: 0, ssl: false, ssl_verify: false,
  host: null, username: null, password: null, server_name: null,
}

function isDefault(key: string, value: unknown) {
  return Object.prototype.hasOwnProperty.call(defaults, key) && defaults[key] === value
}

export function omitRateLimitingDefaults(config?: Record<string, unknown>) {
  if (!config || (config.policy !== 'local' && config.policy !== 'cluster')) {
    return
  }

  for (const [key, value] of Object.entries(config)) {
    if (key !== 'redis' && !key.startsWith('redis_')) {
      continue
    }
    const safe = key === 'redis'
      ? value === null || (typeof value === 'object' && !Array.isArray(value) &&
        Object.entries(value).every(([field, item]) => isDefault(field, item)))
      : isDefault(key.slice(6), value)
    if (!safe) {
      throw new Error('Cannot safely update custom Redis settings')
    }
    delete config[key]
  }
}
