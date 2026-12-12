<script setup lang="ts">
import { isAxiosError } from 'axios'
import { shallowRef, watch } from 'vue'
import { apiService } from '@/services/apiService'
import type { Resource } from '../registry'

const props = defineProps<{ resource: Resource }>()
const fields = shallowRef<Awaited<ReturnType<Resource['read']>>>()
const error = shallowRef('')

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

watch(() => props.resource, async (resource, _, onCleanup) => {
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
    <KBadge>Read only</KBadge>
  </PageHeader>
  <KCard>
    <p
      v-if="error"
      role="alert"
    >
      {{ error }}
    </p>
    <dl v-else-if="fields">
      <div
        v-for="(value, label) in fields"
        :key="label"
        class="resource-field"
      >
        <dt>{{ label }}</dt>
        <dd><KBadge>{{ value }}</KBadge></dd>
      </div>
    </dl>
    <p
      v-else
      role="status"
    >
      Loading…
    </p>
  </KCard>
</template>

<style scoped lang="scss">
.resource-field {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: $kui-space-40 0;
}
</style>
