import axios, {
  type AxiosInstance,
  type CreateAxiosDefaults,
  type AxiosRequestConfig,
} from 'axios'
import { omitRateLimitingDefaults } from '@/extensions/plugins/rate-limiting'
import { confirmWrite, reportUnknown, type Preview } from '@/extensions/confirmation'
import { dirty, environment, environmentLabel, hasCapability, saving, session } from '@/extensions/session'
import { config } from 'config'

const adminApiUrl = config.ADMIN_API_URL

// Shared by the app and the official entities-shared injection point.
export function createAdminClient(options: CreateAxiosDefaults = {}, refreshPluginList?: () => void) {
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
    const resource = parts[1] === 'schemas' ? parts[2] : parts[3] && parts[1] !== 'king-demo' ? parts[3] : parts[1]
    const method = request.method?.toUpperCase()
    if (resource && !hasCapability(resource + '.read')) {
      throw new Error('Access denied')
    }
    if (method === 'GET') {
      return dispatch(request)
    }
    request.headers.set('X-CSRF-Token', user.csrfToken)
    if (resource === 'plugins' && (method === 'POST' || method === 'PATCH')) {
      const plugin = JSON.parse(request.data)
      if (plugin?.name === 'rate-limiting') {
        omitRateLimitingDefaults(plugin.config)
        request.data = JSON.stringify(plugin)
      }
    }
    // The official URL tab sends a shorthand plus the previous port field.
    // Validate, preview and commit the same explicit Gateway entity.
    if (method === 'POST' && ['/services', '/schemas/services/validate'].includes(path)) {
      const fields = JSON.parse(request.data)
      if (fields.url) {
        const upstream = new URL(fields.url)
        if (upstream.username || upstream.password || upstream.search || upstream.hash ||
            !['http:', 'https:'].includes(upstream.protocol)) {
          throw new Error('Use an HTTP or HTTPS service URL without credentials, query or fragment')
        }
        fields.host = upstream.hostname
        fields.protocol = upstream.protocol.slice(0, -1)
        fields.port = Number(upstream.port || (upstream.protocol === 'https:' ? 443 : 80))
        fields.path = upstream.pathname === '/' ? null : upstream.pathname
        delete fields.url
        request.data = JSON.stringify(fields)
      }
    }
    if (method === 'POST' && /^\/schemas\/(services|routes|plugins)\/validate$/.test(path)) {
      return dispatch(request)
    }
    if (saving.value || !hasCapability(resource + '.write') || url.search || !method) {
      throw new Error('Write unavailable')
    }

    // Both official lists send whole rows. Only PluginList opts in, so a
    // plugin editor can still PATCH enabled alongside config and tags.
    const pluginToggle = method === 'PATCH' && refreshPluginList &&
      /^\/(?:(?:routes|services)\/[^/]+\/)?plugins\/[^/]+$/.test(path)
    if (pluginToggle || (method === 'PATCH' && parts[1] === 'services' && parts.length === 3)) {
      const row = JSON.parse(request.data)
      if (row.id === parts[parts.length - 1] && typeof row.enabled === 'boolean') {
        request.data = JSON.stringify({ enabled: row.enabled })
      } else if (pluginToggle) {
        throw new Error('Invalid plugin toggle')
      }
    }

    saving.value = true
    try {
      if (target.isProduction) {
        const body = method === 'DELETE' ? undefined : JSON.parse(request.data)
        const { data } = await axios.post<Preview>('/api/environments/' + target.slug + '/previews',
          { method, path, body },
          { headers: { 'X-CSRF-Token': user.csrfToken }, timeout: 15000 },
        )
        if (!await confirmWrite(environmentLabel(target), method, path, data)) {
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
      if (pluginToggle) refreshPluginList()
      throw error
    } finally {
      saving.value = false
    }
  }
  client.interceptors.response.use(undefined, (error) => {
    if (error.response?.status === 401) {
      location.reload()
    }
    return Promise.reject(error)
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
