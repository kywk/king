<template>
  <KAlert
    v-if="failed"
    appearance="danger"
  >
    King Demo requires version 1.0.0. Check the environment and reload.
  </KAlert>
  <PluginForm
    v-else-if="ready && hasCapability(kingDemo.capability)"
    :config="config"
    :plugin-type="pluginType"
    v-bind="$attrs"
  />
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { PluginForm } from '@kong-ui-public/entities-plugins'
import { apiService } from '@/services/apiService'
import { kingDemo } from '../resources/king-demo'
import { hasCapability } from '../session'

defineOptions({ inheritAttrs: false })
defineProps<{
  config: InstanceType<typeof PluginForm>['$props']['config']
  pluginType: string
}>()

const ready = ref(false)
const failed = ref(false)

onMounted(async () => {
  try {
    await kingDemo.read(apiService)
    ready.value = true
  } catch {
    failed.value = true
  }
})
</script>
