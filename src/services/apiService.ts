import axios, {
  type AxiosInstance,
  type CreateAxiosDefaults,
  type AxiosRequestConfig,
} from 'axios'
import { hasCapability } from '@/extensions/session'
import { config } from 'config'

const adminApiUrl = config.ADMIN_API_URL

// Shared by the app and the official entities-shared injection point.
export function createAdminClient(options: CreateAxiosDefaults = {}) {
  const client = axios.create({ timeout: 30000, ...options })
  client.interceptors.request.use((request) => {
    const url = new URL(client.getUri(request), location.origin)
    const base = new URL(adminApiUrl)
    const resource = url.pathname.slice(base.pathname.length + 1).split('/')[0]
    if (request.method !== 'get' || url.origin !== base.origin ||
        !(url.pathname === base.pathname || url.pathname.startsWith(base.pathname + '/')) ||
        (resource && !hasCapability(resource === 'schemas' ? 'plugins.read' : resource + '.read'))) {
      throw new Error('Gateway request is not allowed')
    }
    return request
  })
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
