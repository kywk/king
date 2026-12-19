<template>
  <ScopeError v-if="status === 'invalid'" />
  <PluginSelect
    v-if="status === 'ready'"
    :key="route.fullPath"
    :config="config"
    available-on-server
  />
</template>

<script setup lang="ts">
import { computed, reactive, toRefs } from 'vue'
import ScopeError from '@/extensions/ScopeError.vue'
import { useParentScope } from '@/composables/useParentScope'
import { useRoute } from 'vue-router'
import { PluginSelect } from '@kong-ui-public/entities-plugins'
import { useBaseGeneralConfig } from '@/composables/useBaseGeneralConfig'

defineOptions({
  name: 'PluginSelect',
})

const route = useRoute()

const { status, entityScope } = useParentScope('plugins')

const config = reactive({
  ...toRefs(useBaseGeneralConfig()),
  entityType: computed(() => entityScope.value?.typeLiteral),
  entityId: computed(() => entityScope.value?.id),
  getCreateRoute: (plugin: string) => ({
    name: 'plugin-create',
    params: {
      pluginType: plugin,
    },
    query: route.query,
  }),
})
</script>
