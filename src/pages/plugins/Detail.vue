<template>
  <PageHeader hide-title>
    <template #title-logo>
      <PluginIcon
        :name="pluginType"
        :alt="pluginType"
        class="plugin-detail-icon"
        :size="50"
      />
      <span class="title">{{ pluginMeta[pluginType]?.name ?? pluginType }}</span>
    </template>
    <HeaderBackButton entity="plugin" />
    <HeaderEditButton
      v-if="canUpdate"
      entity="plugin"
      :route-options="{ query: route.query }"
    />
  </PageHeader>
  <ParentTransfer
    v-if="canUpdate && !route.query.consumerId"
    :id="id"
    :key="route.fullPath"
    :plugin="pluginType"
  />
  <PluginConfigCard
    :config="pluginDetailConfig"
    :scoped-entity-type="entityScope?.typeLiteral"
    :scoped-entity-id="entityScope?.id"
  />
</template>

<script setup lang="ts">
import ParentTransfer from '@/extensions/ParentTransfer.vue'
import { computed, reactive } from 'vue'
import { useRoute } from 'vue-router'
import { PluginConfigCard, PluginIcon } from '@kong-ui-public/entities-plugins'
import { useDetailGeneralConfig } from '@/composables/useDetailGeneralConfig'
import { canRead, mayWritePlugin, pluginScope } from '@/extensions/session'
import { pluginMeta } from '@/pages/plugins/PluginMeta'

defineOptions({
  name: 'PluginDetail',
})

const route = useRoute()

const id = computed(() => (route.params.id as string) ?? '')
const pluginType = computed(() => (route.params.pluginType ?? '') as string)
const canUpdate = computed(() => mayWritePlugin(pluginType.value, 'update', pluginScope(route.query)))
const entityScope = computed(() => {
  if (route.query.serviceId && canRead('service')) {
    return { id: route.query.serviceId as string, typeLiteral: 'services' }
  }
  if (route.query.routeId && canRead('route')) {
    return { id: route.query.routeId as string, typeLiteral: 'routes' }
  }

  if (route.query.consumerId && canRead('consumer')) {
    return { id: route.query.consumerId as string, typeLiteral: 'consumers' }
  }
  return null
})

const pluginDetailConfig = reactive({
  ...useDetailGeneralConfig(),
  entityId: id.value,
  pluginType: pluginType.value,
})
</script>

<style scoped lang="scss">
.plugin-detail-icon {
  margin-right: 8px;
}
</style>
