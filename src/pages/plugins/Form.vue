<template>
  <PageHeader
    class="plugin-form-header"
    :title="pageTitle"
  >
    <KExternalLink
      v-if="docsLink"
      :href="docsLink"
    >
      View documentation
    </KExternalLink>
  </PageHeader>
  <PluginLimits
    v-if="status === 'ready'"
    :name="pluginType"
  />
  <ScopeError v-if="status === 'invalid'" />
  <component
    v-if="status === 'ready'"
    :key="route.fullPath"
    :is="extension?.form ?? PluginForm"
    :config="config"
    :plugin-type="pluginType"
    :plugin-id="pluginId"
    :hide-scope-selection="hideScopeSelection"
    @error:fetch-schema="onFetchSchemaError"
    @update="onSave"
  />
</template>

<script setup lang="ts">
import type { AxiosError } from 'axios'
import { computed, toRefs, reactive } from 'vue'
import PluginLimits from '@/extensions/plugins/PluginLimits.vue'
import ScopeError from '@/extensions/ScopeError.vue'
import { useParentScope } from '@/composables/useParentScope'
import { useRoute, useRouter } from 'vue-router'
import { PluginForm, type EntityRow as PluginSchema } from '@kong-ui-public/entities-plugins'
import { useFormGeneralConfig } from '@/composables/useFormGeneralConfig'
import { useURLFromRouteQuery } from '@/composables/useRedirect'
import { useI18n } from '@/composables/useI18n'
import { useToaster } from '@/composables/useToaster'
import PageHeader from '@/components/PageHeader.vue'
import { registry } from '@/extensions/activeRegistry'
import { pluginMeta } from './PluginMeta'

defineOptions({ name: 'PluginForm' })

const route = useRoute()
const router = useRouter()
const toaster = useToaster()
const { t } = useI18n()

const pluginType = computed(() => route.params.pluginType as string)
const pluginId = computed(() => route.params.id as string)
const pageTitle = computed(() => `${pluginId.value ? 'Edit' : 'New'} Plugin: ${pluginType.value}`)
const extension = computed(() => registry.plugin(pluginType.value))
const docsLink = computed(() => {
  if (extension.value) {
    return extension.value.docsLink
  }
  return pluginMeta[pluginType.value] ? `https://docs.konghq.com/hub/kong-inc/${pluginType.value}` : ''
})

const { status, entityScope } = useParentScope('plugins')

const hideScopeSelection = computed(() => !!entityScope.value)

const redirectPath = useURLFromRouteQuery('redirect')

const cancelRoute = computed(() => {
  return redirectPath.value ?? (router.options?.history?.state?.back as string) ?? { name: 'plugin-list' }
})

const config = reactive({
  ...toRefs(useFormGeneralConfig()),
  cancelRoute,
  entityId: computed(() => entityScope.value?.id ?? ''),
  entityType: computed(() => entityScope.value?.typeLiteral),
  disableConsumerGroupScope: true,
  isNewOtelSchema: true,
})

const onFetchSchemaError = (err: AxiosError) => {
  if (err.response?.status === 404) {
    router.replace({ name: 'not-found' })
  }
}

const onSave = (plugin) => {
  toaster.open({
    appearance: 'success',
    message: pluginId.value
      ? t('entities.plugin.updated', {
        name: (plugin as PluginSchema).name,
      })
      : t('entities.plugin.created', {
        name: (plugin as PluginSchema).name,
      }),
  })

  if (redirectPath.value) {
    router.push(redirectPath.value)

    return
  }

  if (entityScope.value) {
    router.push({
      name: entityScope.value.redirectRouteName,
      params: {
        id: entityScope.value.id,
      },
    })

    return
  }

  router.push({ name: 'plugin-detail', params: { id: plugin.id } })
}
</script>

<style scoped lang="scss">
.plugin-form-header {
  margin-bottom: $kui-space-50;
}
</style>
