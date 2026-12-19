import { computed, shallowRef } from 'vue'
import type { Info } from '@/stores/types'

export const pageSizes = [10, 25, 50, 100]

interface Session {
  userId: string
  displayName: string
  role: 'Administrator'
  csrfToken: string
  pageSize: number
}

export interface Environment {
  slug: string
  displayName: string
  isProduction: boolean
  capabilities: string[]
}

const writablePlugins = new Set<string>()
export const mayWritePlugin = (name: string) => mayWrite('plugin') && writablePlugins.has(name)
export const canCreatePlugin = () => mayWrite('plugin') && writablePlugins.size > 0

const identity = shallowRef<Session>()
const directory = shallowRef<Environment[]>([])
const current = shallowRef<Environment>()
export const session = computed(() => identity.value)
export const environments = computed(() => directory.value)
export const environment = computed(() => current.value)
export const slug = location.pathname.split('/')[1]
export const hasCapability = (name: string) => !!current.value?.capabilities.includes(name)
export const canRead = (entity: string) => ['service', 'route', 'plugin', 'consumer'].includes(entity) && hasCapability(`${entity}s.read`)
export const mayWrite = (entity: string) => entity !== 'consumer' && canRead(entity) && hasCapability(entity + 's.write')
export const saving = shallowRef(false)
export const dirty = shallowRef(false)
export const readOnly = computed(() => !['service', 'route', 'plugin'].some(mayWrite))

export const environmentLabel = (env: Environment) =>
  `${env.displayName}${env.displayName.toLowerCase() === env.slug ? '' : ' (' + env.slug + ')'}${env.isProduction ? ' · PRODUCTION' : ''}`

export const adminUrl = () => {
  if (!current.value) {
    throw new Error('No authorized environment')
  }
  return `${location.origin}/api/environments/${current.value.slug}/admin`
}

export class AccessError extends Error {
  readonly status: number

  constructor(status: number) {
    super('King request failed')
    this.status = status
  }
}

async function request(path: string, method = 'GET', body?: string) {
  const headers = new Headers()
  if (method !== 'GET') {
    if (!identity.value) {
      throw new AccessError(401)
    }
    headers.set('X-CSRF-Token', identity.value.csrfToken)
    if (body) {
      headers.set('Content-Type', 'application/json')
    }
  }
  const response = await fetch(path, { method, headers, body, mode: 'same-origin', cache: 'no-store', redirect: 'error' })
  if (!response.ok) {
    throw new AccessError(response.status)
  }
  return response
}

export async function loadSession(): Promise<Info | undefined> {
  const user: Session = await (await request('/api/session')).json()
  if (user.role !== 'Administrator' || !user.userId || !user.displayName ||
    typeof user.csrfToken !== 'string' || !user.csrfToken || !pageSizes.includes(user.pageSize)) {
    throw new AccessError(403)
  }
  identity.value = user
  const { data }: { data: Environment[] } = await (await request('/api/environments')).json()
  if (!data.every(env => typeof env.slug === 'string' && /^[a-z][a-z0-9-]{0,62}$/.test(env.slug) && typeof env.isProduction === 'boolean' &&
    env.displayName && Array.isArray(env.capabilities) && env.capabilities.every(item => typeof item === 'string'))) {
    throw new AccessError(500)
  }
  directory.value = data
  if (location.pathname === '/' && data.length) {
    return
  }
  const target = data.find(env => env.slug === slug)
  if (!target) {
    throw new AccessError(403)
  }
  current.value = target
  const info: Info = await (await request(adminUrl())).json()
  if (typeof info.version !== 'string' || !info.version || !info.edition || !['community', 'enterprise'].includes(info.edition)) {
    throw new AccessError(502)
  }
  if (info.king_write_supported !== true) {
    current.value = { ...target, capabilities: target.capabilities.filter(c => !c.endsWith('.write')) }
  }
  writablePlugins.clear()
  for (const [name, loaded] of Object.entries(info.plugins?.available_on_server ?? {})) {
    if (loaded === true) writablePlugins.add(name)
  }
  return info
}

export async function savePageSize(pageSize: number) {
  if (!identity.value || !pageSizes.includes(pageSize)) {
    throw new AccessError(400)
  }
  await request('/api/preferences', 'PATCH', JSON.stringify({ pageSize }))
  identity.value = { ...identity.value, pageSize }
}

const logoutChannel = typeof BroadcastChannel === 'function' ? new BroadcastChannel('king-logout') : undefined
logoutChannel?.addEventListener('message', () => location.reload())

export async function logout() {
  await request('/auth/logout', 'POST')
  logoutChannel?.postMessage('logout')
  location.replace('/')
}

const readRoutes: Record<string, string[]> = {
  'service-list': ['service'],
  'service-detail': ['service'],
  'service-detail-routes': ['service', 'route'],
  'service-detail-plugins': ['service', 'plugin'],
  'route-list': ['route'],
  'route-detail': ['route'],
  'route-detail-plugins': ['route', 'plugin'],
  'consumer-list': ['consumer'],
  'consumer-detail': ['consumer'],
  'consumer-detail-plugins': ['consumer', 'plugin'],
  'plugin-list': ['plugin'],
  'plugin-detail': ['plugin'],
}

const writeRoutes = new Map([
  ['service-create', 'service'], ['service-edit', 'service'],
  ['route-create', 'route'], ['route-edit', 'route'],
  ['plugin-select', 'plugin'], ['plugin-create', 'plugin'], ['plugin-edit', 'plugin'],
])

export const canOpen = (name: string) => mayWrite(writeRoutes.get(name) ?? '') || name === 'overview' || name === 'not-found' ||
  (Object.prototype.hasOwnProperty.call(readRoutes, name) && readRoutes[name].every(canRead))
