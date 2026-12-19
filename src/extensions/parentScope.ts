import type { LocationQuery } from 'vue-router'

const parents = {
  consumerId: { typeLiteral: 'consumers', redirectRouteName: 'consumer-detail-plugins' },
  serviceId: { typeLiteral: 'services', redirectRouteName: 'service-detail-plugins' },
  routeId: { typeLiteral: 'routes', redirectRouteName: 'route-detail-plugins' },
} as const
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

// null means explicitly unscoped. Invalid input must never enable Global.
export function parentScope(query: LocationQuery, kind: 'routes' | 'plugins') {
  const keys = Object.keys(query).filter(key => key !== 'redirect')
  if (!keys.length) return null
  const key = keys[0]
  const id = query[key]
  if (keys.length !== 1 || (key !== 'serviceId' && key !== 'routeId' && key !== 'consumerId') ||
    (kind === 'routes' && key !== 'serviceId') || typeof id !== 'string' || !uuid.test(id)) {
    return false
  }
  return { key, id, ...parents[key] }
}
