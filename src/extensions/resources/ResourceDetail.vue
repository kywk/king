<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { KButton, KCard } from '@kong/kongponents'
import { apiService } from '@/services/apiService'
import ResourceFields from './ResourceFields.vue'
import PageHeader from '@/components/PageHeader.vue'
import SessionControls from '../SessionControls.vue'
import { canOpen, hasCapability } from '../session'
import { guiBase } from '../workspaces'
import { details, validRecordId, type DetailKind } from './detailRoutes'

const props = defineProps<{
  kind: DetailKind
  recordId: string
  globalCa?: boolean
}>()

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

const fields = shallowRef<Record<string, string>>()
const failed = shallowRef(false)
const resource = computed(() => details[props.kind])
const back = computed(() => {
  if (props.globalCa) return guiBase
  const name = resource.value.list
  return canOpen(name) ? { name, query: { tab: props.kind } } : { name: 'overview' }
})

watch([() => props.kind, () => props.recordId, () => hasCapability(props.kind + '.get')], async ([kind, recordId, allowed], _, onCleanup) => {
  let active = true
  onCleanup(() => {
    active = false
  })
  fields.value = undefined
  failed.value = false
  try {
    if (!allowed || !validRecordId(recordId)) throw new Error()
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
    if (!Object.values(values).every(value => typeof value === 'string')) throw new Error()
    if (active) fields.value = values
  } catch {
    if (active) failed.value = true
  }
}, { immediate: true })
</script>

<template>
  <main :class="{ 'global-ca': globalCa }">
    <SessionControls
      v-if="globalCa"
      entrance
    />
    <PageHeader :title="resource.label + ' · Details'">
      <KButton
        appearance="tertiary"
        data-testid="header-back-button"
        :to="back"
      >
        {{ globalCa || canOpen(resource.list) ? 'Back to list' : 'Back to overview' }}
      </KButton>
    </PageHeader>
    <KCard title="Configuration">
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
    </KCard>
  </main>
</template>

<style scoped lang="scss">
.global-ca {
  max-width: 800px;
  margin: 4vh auto;
  padding: $kui-space-70;
}
</style>
