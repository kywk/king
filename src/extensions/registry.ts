import { defineAsyncComponent, type Component } from 'vue'
import type { Router } from 'vue-router'
import type { apiService } from '@/services/apiService'
import { demoPlugin } from './plugins/king-demo'
import { status } from './resources/status'
import { kingDemo } from './resources/king-demo'

export interface Resource {
  key: string
  source: 'Kong' | 'King'
  name: string
  path: `/${string}`
  title: string
  capability: `${string}.read`
  badges?: Record<string, (value: string | number) => 'success' | 'danger' | 'warning' | 'neutral'>
  read: (client: Pick<typeof apiService, 'get'>) => Promise<Record<string, string | number>>
}

export interface PluginExtension {
  pluginType: string
  docsLink: string
  form?: Component
}

export function createRegistry(resources: Resource[], plugins: PluginExtension[]) {
  const keys = new Set<string>()
  const paths = new Set<string>()
  const byName = new Map<string, Resource>()
  const byPlugin = new Map<string, PluginExtension>()

  for (const resource of resources) {
    const { key, name, path } = resource
    if (keys.has(key) || byName.has(name) || paths.has(path.toLowerCase())) {
      throw new Error(`Duplicate resource key or route: ${key} (${name}, ${path})`)
    }
    if (!/^\/[a-z0-9-]+(?:\/[a-z0-9-]+)*$/i.test(path)) {
      throw new Error(`Expected a static resource path: ${path}`)
    }
    keys.add(key)
    paths.add(path.toLowerCase())
    byName.set(name, resource)
  }
  for (const plugin of plugins) {
    if (byPlugin.has(plugin.pluginType)) {
      throw new Error(`Duplicate plugin: ${plugin.pluginType}`)
    }
    byPlugin.set(plugin.pluginType, plugin)
  }

  return {
    resources,
    plugin: (type: string) => byPlugin.get(type),
    canOpen(name: string, hasCapability: (capability: string) => boolean) {
      const resource = byName.get(name)
      return !!resource && hasCapability(resource.capability)
    },
    install(router: Router) {
      for (const resource of resources) {
        const { name, path, title } = resource
        if (router.hasRoute(name) || router.resolve(path).name !== 'not-found') {
          throw new Error(`Resource conflicts with existing route: ${name} (${path})`)
        }
        router.addRoute({
          name,
          path,
          meta: { title },
          component: () => import('./resources/ResourcePage.vue'),
          props: { resource },
        })
      }
    },
  }
}

const oauth2: PluginExtension = {
  pluginType: 'oauth2',
  docsLink: 'https://docs.konghq.com/hub/kong-inc/oauth2/',
  form: defineAsyncComponent(() => import('./plugins/OAuth2Form.vue')),
}

export function createManagerRegistry(hasCapability: (capability: string) => boolean) {
  return hasCapability(kingDemo.capability)
    ? createRegistry([status, kingDemo], [oauth2, demoPlugin])
    : createRegistry([status], [oauth2])
}
