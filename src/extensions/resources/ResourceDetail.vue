<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { KButton } from '@kong/kongponents'
import { apiService } from '@/services/apiService'
import ResourceFields from './ResourceFields.vue'

const props = defineProps<{
  kind: 'certificates' | 'ca_certificates' | 'keys' | 'key-sets' | 'vaults'
  recordId: string
  label: string
}>()
defineEmits<{ close: [] }>()

interface Detail {
  id: string
  tags?: string[]
  certificate_info?: { sha256?: string, not_before?: string, not_after?: string, dns_names?: string[] }
  name?: string
  kid?: string
  format?: string
  private_present?: boolean
  set?: { id: string }
  prefix?: string
  sample?: boolean
}

const dialog = ref<HTMLDialogElement>()
const fields = ref<Record<string, string>>()
const failed = ref(false)

onMounted(async () => {
  dialog.value?.showModal()
  const { kind, recordId } = props
  try {
    if (!/^[a-zA-Z0-9_~-][a-zA-Z0-9_.~-]{0,254}$/.test(recordId)) throw new Error()
    const { data } = await apiService.findRecord<Detail>(kind, recordId)
    if (data.id !== recordId) throw new Error()

    // Only display projected metadata, never arbitrary response or error fields.
    const values: Record<string, string> = { ID: data.id }
    if (kind === 'certificates' || kind === 'ca_certificates') {
      const info = data.certificate_info
      values['SHA-256'] = info?.sha256 || 'Unavailable'
      values['Valid from'] = info?.not_before || '—'
      values['Valid until'] = info?.not_after || '—'
      values['DNS names'] = info?.dns_names?.join(', ') || '—'
    } else {
      values.Name = data.name || '—'
      if (kind === 'keys') {
        values['Key ID'] = data.kid || '—'
        values.Format = data.format || '—'
        values['Private key'] = data.private_present ? 'Present (hidden)' : '—'
        values['Key Set ID'] = data.set?.id || '—'
      } else if (kind === 'vaults') {
        values.Prefix = data.prefix || '—'
        values.Scope = data.sample ? 'Synthetic environment' : 'Outside the synthetic environment'
      }
    }
    values.Tags = data.tags?.join(', ') || '—'
    fields.value = values
  } catch {
    failed.value = true
  }
})
</script>

<template>
  <dialog
    ref="dialog"
    aria-labelledby="resource-detail-title"
    @close="$emit('close')"
  >
    <h2 id="resource-detail-title">
      {{ label }} · Details
    </h2>
    <ResourceFields
      v-if="fields"
      :fields="fields"
    />
    <p
      v-else-if="failed"
      role="alert"
    >
      Unable to load details. Check access and refresh the list.
    </p>
    <p
      v-else
      role="status"
    >
      Loading…
    </p>
    <KButton @click="dialog?.close()">
      Back to list
    </KButton>
  </dialog>
</template>

<style scoped lang="scss">
dialog {
  width: min(36rem, 90vw);
  border: 0;
  border-radius: $kui-border-radius-30;
  padding: $kui-space-70;

  &::backdrop {
    background: rgb(0 0 0 / 40%);
  }
}
</style>
