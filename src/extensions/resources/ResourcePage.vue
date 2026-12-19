<script setup lang="ts">
import { isAxiosError } from 'axios'
import { shallowRef, watch } from 'vue'
import { apiService } from '@/services/apiService'
import type { Resource } from '../registry'
import ResourceFields from './ResourceFields.vue'

const props = defineProps<{ resource: Resource }>()
const fields = shallowRef<Awaited<ReturnType<Resource['read']>>>()
const error = shallowRef('')
const refresh = shallowRef(0)

function errorMessage(err: unknown) {
  if (!isAxiosError(err)) {
    return 'The gateway returned an invalid response.'
  }
  const status = err.response?.status
  if (status === 401 || status === 403) {
    return 'You do not have permission to view this resource.'
  }
  if (status === 404 || status === 501) {
    return 'This endpoint is not supported in this environment.'
  }
  return 'The gateway is temporarily unavailable. Try again later.'
}

watch([() => props.resource, refresh], async ([resource], _, onCleanup) => {
  let active = true
  onCleanup(() => {
    active = false
  })
  fields.value = undefined
  error.value = ''
  try {
    const result = await resource.read(apiService)
    if (active) {
      fields.value = result
    }
  } catch (err) {
    if (active) {
      error.value = errorMessage(err)
    }
  }
}, { immediate: true })
</script>

<template>
  <PageHeader :title="resource.title">
    <KButton
      appearance="secondary"
      :disabled="!fields && !error"
      @click="refresh++"
    >
      {{ error ? 'Retry' : 'Refresh' }}
    </KButton>
  </PageHeader>
  <KCard>
    <p
      v-if="error"
      role="alert"
    >
      {{ error }}
    </p>
    <ResourceFields
      v-else-if="fields && Object.keys(fields).length"
      :fields="fields"
    >
      <template #default="{ label, value }">
        <KBadge
          v-if="resource.badges && Object.prototype.hasOwnProperty.call(resource.badges, label)"
          :appearance="resource.badges[label](value)"
        >
          {{ value }}
        </KBadge>
        <template v-else>
          {{ value }}
        </template>
      </template>
    </ResourceFields>
    <p
      v-else-if="fields"
      role="status"
    >
      No data available for this environment.
    </p>
    <p
      v-else
      role="status"
    >
      Loading…
    </p>
  </KCard>
</template>
