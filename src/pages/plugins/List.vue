<template>
  <PageHeader
    v-if="!entityType"
    :title="t('entities.plugin.list.title')"
  >
    <template #below-title>
      <SupportText>
        {{ t('entities.plugin.description') }}
        <KExternalLink :href="docsLink">
          {{ t('global.learn.more') }}
        </KExternalLink>
      </SupportText>
    </template>
  </PageHeader>
  <PluginInventory v-if="!entityType" />
  <PluginList
    :key="revision"
    :cache-identifier="cacheIdentifier"
    :config="pluginListConfig"
    :can-create="canCreate"
    :can-delete="row => canWrite(row, 'delete')"
    :can-edit="canWrite"
    :can-toggle="canWrite"
    :can-retrieve="canRetrieve"
    :can-retrieve-scoped-entity="canRead"
    :can-configure-dynamic-ordering="async () => false"
    @copy:success="onCopySuccess"
    @copy:error="onCopyError"
    @delete:success="onDeleteSuccess"
    @toggle-enabled="onToggleEnabled"
  />
</template>

<script setup lang="ts">
import PluginInventory from '@/extensions/plugins/PluginInventory.vue'
import { computed, provide, reactive, ref } from 'vue'
import { useRoute, type RouteLocationRaw } from 'vue-router'
import { PluginList, type EntityRow, type ViewRouteType, type EntityType as ScopedEntityType } from '@kong-ui-public/entities-plugins'
import type { FilterSchema } from '@kong-ui-public/entities-shared'
import { tableKey, useListGeneralConfig } from '@/composables/useListGeneralConfig'
import { useListRedirect } from '@/composables/useListRedirect'
import { useCopyEventHandlers } from '@/composables/useCopyEventHandlers'
import { useToaster } from '@/composables/useToaster'
import { useI18n } from '@/composables/useI18n'
import { useDocsLink } from '@/composables/useDocsLink'
import { canRead, mayWritePlugin, canCreatePlugin, pluginScope } from '@/extensions/session'
import { createAdminClient } from '@/services/apiService'
import { EntityType } from '@/types'

defineOptions({
  name: 'PluginList',
})

const revision = ref(0)
provide('get-axios-instance', (options: Parameters<typeof createAdminClient>[0]) =>
  createAdminClient(options, () => {
    revision.value++
  }))

const { createRedirectRouteQuery } = useListRedirect()
const toaster = useToaster()
const { t } = useI18n()
const docsLink = useDocsLink(EntityType.Plugin)
const route = useRoute()
const cacheIdentifier = computed(() => tableKey('plugins', entityType.value, String(route.params.id ?? '')))
const entityType = computed(() => route.meta?.scopedIn as ScopedEntityType)
const scopedQuery = computed(() => {
  switch (entityType.value) {
    case 'services':
      return { serviceId: route.params?.id }
    case 'routes':
      return { routeId: route.params?.id }
    case 'consumers':
      return { consumerId: route.params?.id }
    default:
      return {}
  }
})

const createRoute = computed(() => {
  return {
    name: 'plugin-select',
    query: {
      ...scopedQuery.value,
    },
  }
})

const getScopedEntityViewRoute = (type: ViewRouteType, id: string): RouteLocationRaw => {
  return {
    name: `${type}-detail`,
    params: {
      id,
    },
  }
}

const getViewRoute = (plugin: Pick<EntityRow, 'id' | 'name'>) => {
  return {
    name: 'plugin-detail',
    params: {
      id: plugin.id,
      pluginType: plugin.name,
    },
    query: {
      ...scopedQuery.value,
      ...createRedirectRouteQuery(),
    },
  }
}

const getEditRoute = (plugin: EntityRow) => ({
  name: 'plugin-edit',
  params: {
    id: plugin.id,
    pluginType: plugin.name,
  },
  query: {
    ...scopedQuery.value,
    ...(route.name !== 'plugin-list' ? createRedirectRouteQuery() : {}),
  },
})

const filterSchema: FilterSchema = {
  name: {
    type: 'text',
  },
  enabled: {
    type: 'select',
    values: ['true', 'false'],
  },
  instanceName: {
    type: 'text',
  },
}

const pluginListConfig = reactive({
  ...useListGeneralConfig(),
  entityType,
  entityId: route.params?.id as string,
  createRoute,
  getViewRoute,
  getEditRoute,
  getScopedEntityViewRoute,
  getConfigureDynamicOrderingRoute: getViewRoute,
  filterSchema,
})

const canCreate = () => canCreatePlugin(pluginScope(scopedQuery.value))
const canWrite = (row: EntityRow, action = 'update') => !row.consumer_group &&
  (entityType.value === 'consumers'
    ? !row.route && !row.service && row.consumer?.id === route.params.id
    : !row.consumer) &&
  mayWritePlugin(row.name, action, row.consumer ? 'consumer' : row.route ? 'route' : row.service ? 'service' : 'global')
const canRetrieve = async () => canRead('plugin')

const { onCopySuccess, onCopyError } = useCopyEventHandlers()

const onDeleteSuccess = (entity: EntityRow) => {
  toaster.open({
    appearance: 'success',
    message: t('entities.plugin.deleted', {
      name: entity.instance_name ?? entity.name,
    }),
  })
}

const onToggleEnabled = (isEnabled: boolean, entity: EntityRow) => {
  toaster.open({
    appearance: 'success',
    message: t(isEnabled ? 'entities.plugin.enabled' : 'entities.plugin.disabled', {
      name: entity.instance_name ?? entity.name,
    }),
  })
}
</script>
