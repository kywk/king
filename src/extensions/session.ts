import { computed, shallowRef } from 'vue'
import { detailKinds, details, validRecordId } from './resources/detailRoutes'
import { apiBase, guiBase, workspaceId, workspaces } from './workspaces'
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
  enterpriseWorkspaces?: boolean
  slug: string
  displayName: string
  isProduction: boolean
  capabilities: string[]
}

interface Operation {
  id: string
  plugin?: string
  scopes?: string[]
}

interface Manifest {
  plugins?: Array<{ name: string, version?: string, loaded: boolean, fields?: string, extra?: boolean }>
  revision: string
  scope: { environment: string, workspaceId: string | null }
  operations: Operation[]
  limitations: string[]
}

const manifest = shallowRef<Manifest>()
export const pluginInventory = computed(() => manifest.value?.plugins?.map(plugin => ({
  ...plugin,
  actions: manifest.value?.operations.filter(op => op.plugin === plugin.name) ?? [],
})))
export const rootUnavailable = computed(() => manifest.value?.limitations.includes('ROOT_UNAVAILABLE'))
export const hasCapability = (id: string) => !!manifest.value?.operations.some(op => op.id === id)
export const canRead = (entity: string) => hasCapability(entity + 's.get')
export const mayWrite = (entity: string) => ['create', 'update', 'delete'].some(action => hasCapability(entity + 's.' + action))
export const pluginScope = (query: Record<string, unknown>) => query.consumerId ? 'consumer' : query.routeId ? 'route' : query.serviceId ? 'service' : 'global'
export const mayWritePlugin = (name: string, action: string, scope: string) =>
  !!manifest.value?.operations.some(op => op.id === 'plugins.' + action && op.plugin === name && op.scopes?.includes(scope))
export const canCreatePlugin = (scope: string) =>
  !!manifest.value?.operations.some(op => op.id === 'plugins.create' && op.scopes?.includes(scope))

const identity = shallowRef<Session>()
const directory = shallowRef<Environment[]>([])
const current = shallowRef<Environment>()
export const session = computed(() => identity.value)
export const environments = computed(() => directory.value)
export const environment = computed(() => current.value)
export const slug = location.pathname.split('/')[1]
export const saving = shallowRef(false)
export const dirty = shallowRef(false)
export const readOnly = computed(() => !['service', 'route', 'plugin', 'consumer', 'upstream', 'target', 'certificate', 'ca_certificate', 'sni', 'key', 'key-set', 'vault'].some(mayWrite))

export const environmentLabel = (env: Environment) =>
  `${env.displayName}${env.displayName.toLowerCase() === env.slug ? '' : ' (' + env.slug + ')'}${env.isProduction ? ' · PRODUCTION' : ''}`

export const adminUrl = () => {
  if (!current.value) {
    throw new Error('No authorized environment')
  }
  return `${location.origin}${apiBase}/admin`
}

export class AccessError extends Error {
  readonly status: number

  constructor(status: number) {
    super('King request failed')
    this.status = status
  }
}

export async function request(path: string, method = 'GET', body?: string, previewId?: string) {
  const headers = new Headers()
  if (method !== 'GET') {
    if (!identity.value) {
      throw new AccessError(401)
    }
    headers.set('X-CSRF-Token', identity.value.csrfToken)
    if (previewId) headers.set('X-King-Preview', previewId)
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

export async function refreshCapabilities() {
  try {
    const data: Manifest = await (await request(apiBase + '/capabilities')).json()
    if (typeof data.revision !== 'string' || !data.revision || data.scope?.environment !== slug ||
      data.scope.workspaceId !== workspaceId || !Array.isArray(data.limitations) || !Array.isArray(data.operations) ||
      !data.operations.every(op => typeof op.id === 'string' && (!/^plugins\.(create|update|delete)$/.test(op.id) ||
        (typeof op.plugin === 'string' && op.plugin && Array.isArray(op.scopes) && op.scopes.length)))) {
      throw new AccessError(502)
    }
    const changed = manifest.value?.revision !== data.revision
    manifest.value = data
    return changed
  } catch (error) {
    manifest.value = undefined
    if (current.value && error instanceof AccessError && [401, 403].includes(error.status)) {
      identity.value = undefined
      directory.value = []
      current.value = undefined
    }
    throw error
  }
}

// Enterprise global administration runs outside the workspace router.
const globalPath = location.pathname.slice(guiBase.length)
export const globalCaId = globalPath.startsWith('ca-certificates/') ? globalPath.slice('ca-certificates/'.length) : ''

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
  if (target.enterpriseWorkspaces) {
    workspaces.value = (await (await request('/api/environments/' + slug + '/workspaces')).json()).data
    if (workspaceId && !workspaces.value.some(row => row.id === workspaceId)) throw new AccessError(403)
    if (!workspaceId && location.pathname !== guiBase && !validRecordId(globalCaId)) throw new AccessError(403)
  } else if (workspaceId) {
    throw new AccessError(403)
  }
  current.value = target
  await refreshCapabilities()
  document.addEventListener('visibilitychange', async () => {
    if (document.visibilityState === 'visible' && !saving.value) {
      try {
        await refreshCapabilities()
      } catch {
        location.reload()
      }
    }
  })
  if (target.enterpriseWorkspaces && !workspaceId) {
    if (globalCaId && !hasCapability('ca_certificates.get')) throw new AccessError(403)
    return
  }
  if (rootUnavailable.value) return {}
  const info: Info = await (await request(adminUrl())).json()
  if (typeof info.version !== 'string' || !info.version || !info.edition || !['community', 'enterprise'].includes(info.edition)) {
    throw new AccessError(502)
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

const routes = new Map<string, string[]>([
  ['consumer-groups', ['consumer_groups.list']],
  ['secrets', ['keys.list', 'key-sets.list', 'vaults.list']],
  ['tls', workspaceId ? ['certificates.list', 'snis.list'] : ['certificates.list', 'ca_certificates.list', 'snis.list']],
  ['overview', []], ['not-found', []],
  ['upstream-list', ['upstreams.list']],
  ['upstream-create', ['upstreams.create']],
  ['upstream-edit', ['upstreams.get', 'upstreams.update']],
  ['upstream-detail', ['upstreams.get']],
  ['upstream-detail-targets', ['upstreams.get', 'targets.list']],
  ['plugin-select', ['plugins.create']],
])
for (const kind of detailKinds) {
  if (workspaceId && kind === 'ca_certificates') continue
  routes.set(details[kind].entity + '-detail', [kind + '.get'])
}
for (const entity of ['service', 'route', 'plugin', 'consumer']) {
  const resource = entity + 's'
  routes.set(entity + '-list', [resource + '.list'])
  routes.set(entity + '-detail', [resource + '.get'])
  routes.set(entity + '-create', [resource + '.create'])
  routes.set(entity + '-edit', [resource + '.get', resource + '.update'])
  if (entity !== 'plugin') {
    routes.set(entity + '-detail-plugins', [resource + '.get', 'plugins.list'])
  }
}
routes.set('service-detail-routes', ['services.get', 'routes.list'])

export const canOpen = (name: string) => !!routes.get(name)?.every(hasCapability)
