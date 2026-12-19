import {
  createRouter, createWebHistory, type RouteRecordRaw, type RouteLocationNormalized,
} from 'vue-router'

import { config } from 'config'
import { detailKinds, details, type DetailKind } from './extensions/resources/detailRoutes'
import { registry } from './extensions/activeRegistry'
import { canOpen, hasCapability, mayWritePlugin, canCreatePlugin, pluginScope } from './extensions/session'

const routes: Array<RouteRecordRaw> = [
  { name: 'consumer-groups', path: '/consumer-groups', component: () => import('@/extensions/consumer_groups.vue'), meta: { title: 'Consumer Groups' } },
  { name: 'secrets', path: '/secrets', component: () => import('@/extensions/KeyVaultManager.vue'), meta: { title: 'Keys & Vaults' } },
  { name: 'tls', path: '/tls', component: () => import('@/extensions/TLS.vue'), meta: { title: 'TLS' } },
  // overview page
  {
    name: 'overview',
    path: '/',
    component: () => import('@/pages/overview/Overview.vue'),
    meta: {
      title: 'Overview',
    },
  },

  // not found page
  {
    name: 'not-found',
    path: '/:pathMatch(.*)*',
    component: () => import('@/pages/NotFound.vue'),
    meta: {
      title: 'Not Found',
    },
  },

  // service pages
  {
    name: 'service-list',
    path: '/services',
    component: () => import('@/pages/services/List.vue'),
    meta: {
      entity: 'service',
      title: 'Gateway Services',
    },
  },
  {
    name: 'service-create',
    path: '/services/create',
    component: () => import('@/pages/services/Form.vue'),
    meta: {
      entity: 'service',
      title: 'Create Gateway Service',
    },
  },
  {
    name: 'service-edit',
    path: '/services/:id/edit',
    component: () => import('@/pages/services/Form.vue'),
    meta: {
      entity: 'service',
      title: 'Edit Gateway Service',
    },
  },
  {
    name: 'service-detail',
    path: '/services/:id',
    component: () => import('@/pages/services/Detail.vue'),
    meta: {
      entity: 'service',
      title: 'View Gateway Service',
    },
    children: [
      {
        name: 'service-detail-routes',
        path: 'routes',
        component: () => import('@/pages/routes/List.vue'),
        meta: {
          entity: 'service',
          title: 'Gateway Service Routes',
        },
      },
      {
        name: 'service-detail-plugins',
        path: 'plugins',
        component: () => import('@/pages/plugins/List.vue'),
        meta: {
          entity: 'service',
          scopedIn: 'services',
          title: 'Gateway Service Plugins',
        },
      },
    ],
  },

  // route pages
  {
    name: 'route-list',
    path: '/routes',
    component: () => import('@/pages/routes/List.vue'),
    meta: {
      entity: 'route',
      title: 'Routes',
    },
  },
  {
    name: 'route-create',
    path: '/routes/create',
    component: () => import('@/pages/routes/Form.vue'),
    meta: {
      entity: 'route',
      title: 'Create Route',
    },
  },
  {
    name: 'route-edit',
    path: '/routes/:id/edit',
    component: () => import('@/pages/routes/Form.vue'),
    meta: {
      entity: 'route',
      title: 'Edit Route',
    },
  },
  {
    name: 'route-detail',
    path: '/routes/:id',
    component: () => import('@/pages/routes/Detail.vue'),
    meta: {
      entity: 'route',
      title: 'View Route',
    },
    children: [
      {
        name: 'route-detail-plugins',
        path: 'plugins',
        component: () => import('@/pages/plugins/List.vue'),
        meta: {
          entity: 'route',
          scopedIn: 'routes',
          title: 'Route Plugins',
        },
      },
    ],
  },

  // consumer pages
  {
    name: 'consumer-create',
    path: '/consumers/create',
    component: () => import('@/pages/consumers/Form.vue'),
    meta: { entity: 'consumer', title: 'Create Consumer' },
  },
  {
    name: 'consumer-edit',
    path: '/consumers/:id([a-zA-Z0-9_-]+)/edit',
    component: () => import('@/pages/consumers/Form.vue'),
    meta: { entity: 'consumer', title: 'Edit Consumer' },
  },
  {
    name: 'consumer-list',
    path: '/consumers',
    component: () => import('@/pages/consumers/List.vue'),
    meta: {
      entity: 'consumer',
      title: 'Consumers',
    },
  },
  {
    name: 'consumer-detail',
    path: '/consumers/:id([a-zA-Z0-9_-]+)',
    component: () => import('@/pages/consumers/Detail.vue'),
    meta: {
      entity: 'consumer',
      title: 'View Consumer',
    },
    children: [
      {
        name: 'consumer-detail-plugins',
        path: 'plugins',
        component: () => import('@/pages/plugins/List.vue'),
        meta: { entity: 'consumer', scopedIn: 'consumers', title: 'Consumer Plugins' },
      },
    ],
  },

  // plugin pages
  {
    name: 'plugin-list',
    path: '/plugins',
    component: () => import('@/pages/plugins/List.vue'),
    meta: {
      entity: 'plugin',
      title: 'Plugins',
    },
  },
  {
    name: 'plugin-select',
    path: '/plugins/select',
    component: () => import('@/pages/plugins/Select.vue'),
    meta: {
      entity: 'plugin',
      title: 'Select Plugin',
    },
  },
  {
    name: 'plugin-create',
    path: '/plugins/:pluginType/create',
    component: () => import('@/pages/plugins/Form.vue'),
    meta: {
      entity: 'plugin',
      title: 'Create Plugin',
    },
  },
  {
    name: 'plugin-edit',
    path: '/plugins/:pluginType/:id/edit',
    component: () => import('@/pages/plugins/Form.vue'),
    meta: {
      entity: 'plugin',
      title: 'Edit Plugin',
    },
  },
  {
    name: 'plugin-detail',
    path: '/plugins/:pluginType/:id',
    component: () => import('@/pages/plugins/Detail.vue'),
    meta: {
      entity: 'plugin',
      title: 'View Plugin',
    },
  },

  // upstream pages
  {
    name: 'upstream-list',
    path: '/upstreams',
    component: () => import('@/pages/upstreams/List.vue'),
    meta: {
      entity: 'upstream',
      title: 'Upstreams',
    },
  },
  {
    name: 'upstream-create',
    path: '/upstreams/create',
    component: () => import('@/pages/upstreams/Form.vue'),
    meta: {
      entity: 'upstream',
      title: 'Create Upstream',
    },
  },
  {
    name: 'upstream-edit',
    path: '/upstreams/:id/edit',
    component: () => import('@/pages/upstreams/Form.vue'),
    meta: {
      entity: 'upstream',
      title: 'Edit Upstream',
    },
  },
  {
    name: 'upstream-detail',
    path: '/upstreams/:id',
    component: () => import('@/pages/upstreams/Detail.vue'),
    meta: {
      entity: 'upstream',
      title: 'View Upstream',
    },
    children: [
      {
        name: 'upstream-detail-targets',
        path: 'targets',
        component: () => import('@/pages/upstreams/TargetList.vue'),
        meta: {
          entity: 'upstream',
          title: 'Upstream Targets',
        },
      },
    ],
  },

  // sni pages
  {
    name: 'sni-list',
    path: '/snis',
    component: () => import('@/pages/snis/List.vue'),
    meta: {
      entity: 'sni',
      title: 'SNIs',
    },
  },
  {
    name: 'sni-create',
    path: '/snis/create',
    component: () => import('@/pages/snis/Form.vue'),
    meta: {
      entity: 'sni',
      title: 'Create SNI',
    },
  },
  {
    name: 'sni-edit',
    path: '/snis/:id/edit',
    component: () => import('@/pages/snis/Form.vue'),
    meta: {
      entity: 'sni',
      title: 'Edit SNI',
    },
  },

  // key set pages
  {
    name: 'key-set-list',
    path: '/key-sets',
    component: () => import('@/pages/key-sets/List.vue'),
    meta: {
      entity: 'key-set',
      title: 'Key Sets',
    },
  },
  {
    name: 'key-set-create',
    path: '/key-sets/create',
    component: () => import('@/pages/key-sets/Form.vue'),
    meta: {
      entity: 'key-set',
      title: 'Create Key Set',
    },
  },
  {
    name: 'key-set-edit',
    path: '/key-sets/:id/edit',
    component: () => import('@/pages/key-sets/Form.vue'),
    meta: {
      entity: 'key-set',
      title: 'Edit Key Set',
    },
  },
  {
    ...detailRoute('key-sets'),
    children: [
      {
        name: 'key-set-detail-keys',
        path: 'keys',
        component: () => import('@/pages/keys/List.vue'),
        meta: {
          entity: 'key-set',
          title: 'Key Set Keys',
        },
      },
    ],
  },

  // Data plane nodes pages
  // {
  //   name: 'data-plane-nodes',
  //   path: '/data-plane-nodes',
  //   component: () => import('@/pages/data-plane-nodes/List.vue'),
  //   meta: {
  //     entity: 'data-plane-node',
  //     title: 'Data Plane Nodes',
  //   },
  // },
]

// Key Sets have explicit list and form routes above.
detailKinds.filter(kind => kind !== 'key-sets').forEach(kind => {
  const { entity, label } = details[kind]
  const plural = entity + 's'

  routes.push(
    {
      name: `${entity}-list`,
      path: `/${plural}`,
      component: () => import(`@/pages/${plural}/List.vue`),
      meta: {
        entity,
        title: `${label}s`,
      },
    },
    {
      name: `${entity}-create`,
      path: `/${plural}/create`,
      component: () => import(`@/pages/${plural}/Form.vue`),
      meta: {
        entity,
        title: `Create ${label}`,
      },
    },
    {
      name: `${entity}-edit`,
      path: `/${plural}/:id/edit`,
      component: () => import(`@/pages/${plural}/Form.vue`),
      meta: {
        entity,
        title: `Edit ${label}`,
      },
    },
    detailRoute(kind),
  )
})

function detailRoute(kind: DetailKind) {
  const { entity, label, list } = details[kind]
  return {
    name: entity + '-detail',
    path: '/' + entity + 's/:id',
    component: () => import('@/extensions/resources/ResourceDetail.vue'),
    props: (route: RouteLocationNormalized) => ({ kind, recordId: route.params.id }),
    meta: { entity, title: 'View ' + label, list },
  }
}

export const router = createRouter({
  history: createWebHistory(config.ADMIN_GUI_PATH),
  routes,
})

registry.install(router)

router.beforeEach((to) => {
  const name = String(to.name)
  const reservedConsumerPath = to.meta.entity === 'consumer' && String(to.params.id).toLowerCase() === 'create'
  const unsupportedPlugin = (name === 'plugin-select' && !canCreatePlugin(pluginScope(to.query))) ||
    (['plugin-create', 'plugin-edit'].includes(name) && !mayWritePlugin(String(to.params.pluginType), name === 'plugin-create' ? 'create' : 'update', pluginScope(to.query)))
  if (reservedConsumerPath || unsupportedPlugin || (!canOpen(name) && !registry.canOpen(name, hasCapability))) {
    return { name: 'not-found', params: { pathMatch: to.path.slice(1).split('/') }, replace: true }
  }
})
