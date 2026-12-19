import { groupResource } from '@/extensions/consumer_groups'
import axios, {
  type AxiosInstance,
  type CreateAxiosDefaults,
  type AxiosRequestConfig,
} from 'axios'
import { omitRateLimitingDefaults } from '@/extensions/plugins/rate-limiting'
import { confirmWrite, reportUnknown, type Preview } from '@/extensions/confirmation'
import { dirty, environment, environmentLabel, hasCapability, mayWrite, mayWritePlugin, pluginScope, refreshCapabilities, saving, session } from '@/extensions/session'
import { apiBase, writeScope } from '@/extensions/workspaces'
import { config } from 'config'

const adminApiUrl = config.ADMIN_API_URL

// Shared by the app and the official entities-shared injection point.
export function createAdminClient(options: CreateAxiosDefaults = {}, refreshList?: () => void) {
  const client = axios.create({ timeout: 30000, ...options })
  const dispatch = axios.getAdapter(client.defaults.adapter)
  client.defaults.adapter = async (request) => {
    const url = new URL(client.getUri(request), location.origin)
    const base = new URL(adminApiUrl)
    const target = environment.value
    const user = session.value
    if (!target || !user || url.origin !== base.origin ||
        !(url.pathname === base.pathname || url.pathname.startsWith(base.pathname + '/'))) {
      throw new Error('Invalid management destination')
    }
    const path = url.pathname.slice(base.pathname.length)
    const parts = path.split('/')
    const resource = parts[1] === 'consumer_groups' ? groupResource(parts[3]) : parts[1] === 'schemas' ? parts[2] : parts[3] && parts[1] !== 'king-demo' ? parts[3] : parts[1]
    const method = request.method?.toUpperCase()
    if (method === 'GET') {
      const action = parts[1] === 'schemas' ? 'get' : ['status', 'king-demo', 'iam-native'].includes(resource) ? 'read' : parts.length % 2 ? 'get' : 'list'
      if (resource && !hasCapability(resource + '.' + action)) {
        throw new Error('Access denied')
      }
      return dispatch(request)
    }
    request.headers.set('X-CSRF-Token', user.csrfToken)
    // Only list clients opt into the official whole-row toggle payload.
    const listToggle = method === 'PATCH' && refreshList &&
      /^\/(?:services|(?:(?:routes|services|consumers)\/[^/]+\/)?plugins)\/[^/]+$/.test(path)
    if (!listToggle && resource === 'plugins' && (method === 'POST' || method === 'PATCH')) {
      const plugin = JSON.parse(request.data)
      if (plugin?.name === 'rate-limiting') {
        omitRateLimitingDefaults(plugin.config)
        request.data = JSON.stringify(plugin)
      }
    }
    // The official URL tab sends a shorthand plus the previous port field.
    // Validate, preview and commit the same explicit Gateway entity.
    if ((method === 'POST' && ['/services', '/schemas/services/validate'].includes(path)) ||
        (method === 'PATCH' && /^\/services\/[^/]+$/.test(path) && !listToggle)) {
      const fields = JSON.parse(request.data)
      if (Array.isArray(fields.ca_certificates)) {
        fields.ca_certificates = fields.ca_certificates.map((id: string) => id.trim())
      }
      if (method === 'POST' && fields.url) {
        const upstream = new URL(fields.url)
        if (upstream.username || upstream.password || upstream.search || upstream.hash ||
            !['http:', 'https:', 'ws:', 'wss:'].includes(upstream.protocol)) {
          throw new Error('Use an HTTP(S) or WebSocket service URL without credentials, query or fragment')
        }
        fields.host = upstream.hostname
        fields.protocol = upstream.protocol.slice(0, -1)
        fields.port = Number(upstream.port || (['https:', 'wss:'].includes(upstream.protocol) ? 443 : 80))
        fields.path = upstream.pathname === '/' ? null : upstream.pathname
        delete fields.url
      }
      request.data = JSON.stringify(fields)
    }
    if (method === 'POST' && /^\/schemas\/(services|routes|plugins|consumers|upstreams|targets)\/validate$/.test(path)) {
      if (!mayWrite(resource.slice(0, -1))) throw new Error('Validation unavailable')
      return dispatch(request)
    }
    const action = method === 'POST' ? 'create' : method === 'PATCH' ? 'update' : method === 'DELETE' ? 'delete' : method === 'PUT' && resource === 'targets' ? parts[5] : ''
    if (saving.value || !action || url.search || !method) {
      throw new Error('Write unavailable')
    }

    saving.value = true
    try {
      if (await refreshCapabilities() || !hasCapability(resource + '.' + action)) {
        throw new Error('Write unavailable')
      }
      const row = request.data && JSON.parse(request.data)
      if (resource === 'plugins' && row?.name) {
        const scope = row.consumer || parts[1] === 'consumers' ? 'consumer' : row.route || parts[1] === 'routes' ? 'route' : row.service || parts[1] === 'services' ? 'service' : 'global'
        if (!mayWritePlugin(row.name, action, scope)) throw new Error('Plugin unavailable')
      }
      if (listToggle) {
        if (row?.id === parts[parts.length - 1] && typeof row.enabled === 'boolean') {
          request.data = JSON.stringify({ enabled: row.enabled })
        } else {
          throw new Error('Invalid list toggle')
        }
      }
      if (target.isProduction || parts[1] === 'consumer_groups' || ['iam', 'workspaces', 'certificates', 'ca_certificates', 'snis', 'keys', 'key-sets', 'vaults'].includes(resource)) {
        const body = method === 'DELETE' || method === 'PUT' ? undefined : JSON.parse(request.data)
        const { data } = await axios.post<Preview>(apiBase + '/previews',
          { method, path, body },
          { headers: { 'X-CSRF-Token': user.csrfToken }, timeout: 15000 },
        )
        if (!await confirmWrite(writeScope(environmentLabel(target), target.enterpriseWorkspaces), method, path, data)) {
          throw new axios.CanceledError('Change cancelled')
        }
        request.headers.set('X-King-Preview', data.previewId)
        if (method === 'DELETE') {
          request.headers.set('X-King-Delete-Target', data.deleteTarget)
        }
      }
      try {
        const response = await dispatch(request)
        dirty.value = false
        return response
      } catch (err) {
        if (axios.isAxiosError(err) && (!err.response || err.response.data?.kingCode === 'WRITE_OUTCOME_UNKNOWN')) {
          reportUnknown(err.response?.headers['x-request-id'] || '')
        }
        throw err
      }
    } catch (error) {
      if (listToggle) refreshList()
      throw error
    } finally {
      saving.value = false
    }
  }
  client.interceptors.response.use((response) => {
    // PluginSelect reads the Gateway root. Axios decodes JSON after the adapter.
    const available = response.data?.plugins?.available_on_server
    if (available) {
      const scope = pluginScope(Object.fromEntries(new URLSearchParams(location.search)))
      for (const name of Object.keys(available)) {
        if (!mayWritePlugin(name, 'create', scope)) delete available[name]
      }
    }
    return response
  }, async (error) => {
    if (error.response?.status === 401 || !session.value) {
      location.reload()
    }
    if ([403, 409].includes(error.response?.status)) {
      try {
        await refreshCapabilities()
      } catch {
        location.reload()
      }
    }
    throw error
  })
  return client
}

class ApiService {
  instance: AxiosInstance = createAdminClient()

  getInfo() {
    return this.instance.get(`${adminApiUrl}`)
  }

  // entity-specific methods
  findAll<T>(entity: string, params: Record<string, unknown>) {
    return this.instance.get<T>(`${adminApiUrl}/${entity}`, { params })
  }

  findRecord<T>(entity: string, id: string) {
    return this.instance.get<T>(`${adminApiUrl}/${entity}/${id}`)
  }

  createRecord(entity: string, data: Record<string, unknown>) {
    return this.instance.post(`${adminApiUrl}/${entity}`, data)
  }

  updateRecord(entity: string, id: string, data: Record<string, unknown>) {
    return this.instance.patch(`${adminApiUrl}/${entity}/${id}`, data)
  }

  deleteRecord(entity: string, id: string) {
    return this.instance.delete(`${adminApiUrl}/${entity}/${id}`)
  }

  // generic methods
  get<T>(url = '', config: AxiosRequestConfig = {}) {
    return this.instance.get<T>(`${adminApiUrl}/${url}`, config)
  }

  post(url = '', data?: Record<string, unknown>, config: AxiosRequestConfig = {}) {
    return this.instance.post(`${adminApiUrl}/${url}`, data, config)
  }

  put(url = '', data?: Record<string, unknown>, config: AxiosRequestConfig = {}) {
    return this.instance.put(`${adminApiUrl}/${url}`, data, config)
  }

  patch(url = '', data?: Record<string, unknown>, config: AxiosRequestConfig = {}) {
    return this.instance.patch(`${adminApiUrl}/${url}`, data, config)
  }

  delete(url = '', config: AxiosRequestConfig = {}) {
    return this.instance.delete(`${adminApiUrl}/${url}`, config)
  }
}

export const apiService = new ApiService()
