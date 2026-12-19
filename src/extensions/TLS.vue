<script setup lang="ts">
import { KButton, KCard } from '@kong/kongponents'
import { isCancel, isAxiosError } from 'axios'
import { computed, onMounted, ref, watch } from 'vue'
import { apiService } from '@/services/apiService'
import { useRoute, useRouter } from 'vue-router'
import { detailLink, validRecordId } from './resources/detailRoutes'
import { guiBase, workspaceId } from './workspaces'
import { hasCapability, saving } from './session'

const labels = { certificates: 'Certificates', ca_certificates: 'CA certificates', snis: 'SNIs' }
type Kind = keyof typeof labels
interface Row {
  id: string
  tags?: string[]
  name?: string
  certificate?: { id: string }
  certificate_info?: { sha256: string, not_before: string, not_after: string, dns_names: string[] }
}
interface Page {
  data: Row[], offset?: string, next?: string
}

const props = defineProps<{ globalCa?: boolean }>()
const visible = computed(() => (Object.keys(labels) as Kind[]).filter(key =>
  (props.globalCa ? key === 'ca_certificates' : !workspaceId || key !== 'ca_certificates') && hasCapability(key + '.list')))
const route = props.globalCa ? undefined : useRoute()
const router = props.globalCa ? undefined : useRouter()
const kind = computed<Kind>(() => {
  if (props.globalCa) return 'ca_certificates'
  const tab = route?.query.tab
  return visible.value.find(key => key === tab) ?? 'certificates'
})
watch(kind, () => edit())

function selectTab(tab: Kind) {
  if (tab === kind.value) edit()
  else router?.push({ query: { tab } })
}

const rows = ref<Record<Kind, Row[]>>({ certificates: [], ca_certificates: [], snis: [] })
const editing = ref<Row | null>()
const name = ref('')
const parent = ref('')
const tags = ref('')
const cert = ref<HTMLInputElement>()
const key = ref<HTMLInputElement>()
const error = ref('')
const loading = ref(false)
const busy = computed(() => loading.value || saving.value)
const can = (action: string) => hasCapability(kind.value + '.' + action)

async function list(resource: Kind) {
  if (!visible.value.includes(resource)) return []
  const items: Row[] = []
  const seen = new Set<string>()
  let offset: string | undefined
  do {
    const page: Page = (await apiService.findAll<Page>(resource, { size: 100, offset })).data
    items.push(...page.data)
    offset = page.offset || (page.next && new URL(page.next, location.origin).searchParams.get('offset')) || undefined
    if (page.next && !offset) throw new Error()
    if (offset) {
      if (seen.has(offset)) throw new Error()
      seen.add(offset)
    }
  } while (offset)
  return items
}

async function refresh() {
  loading.value = true
  error.value = ''
  try {
    const [certificates, ca, snis] = await Promise.all([list('certificates'), list('ca_certificates'), list('snis')])
    rows.value = { certificates, ca_certificates: ca, snis }
  } catch {
    rows.value = { certificates: [], ca_certificates: [], snis: [] }
    error.value = 'Unable to reload TLS resources. Refresh before making changes.'
  } finally {
    loading.value = false
  }
}
onMounted(refresh)

function edit(row?: Row | null) {
  editing.value = row
  tags.value = row?.tags?.join(', ') || ''
  name.value = row?.name || ''
  parent.value = row?.certificate?.id || ''
  error.value = ''
}

async function change(remove?: Row) {
  if (busy.value) return
  loading.value = true
  error.value = ''
  try {
    const resource = kind.value
    if (remove) {
      await apiService.deleteRecord(resource, remove.id)
    } else {
      const body: Record<string, unknown> = {}
      if (tags.value !== (editing.value?.tags?.join(', ') || '')) {
        body.tags = tags.value.split(',').map(tag => tag.trim()).filter(Boolean)
      }
      if (resource === 'snis') {
        body.name = name.value
        body.certificate = { id: parent.value }
      } else {
        const pem = cert.value?.files?.[0]
        const secret = key.value?.files?.[0]
        if (resource === 'certificates' && !!pem !== !!secret) {
          error.value = 'Select both a certificate and its private key to rotate.'
          return
        }
        if (pem) body.cert = await pem.text()
        if (secret) body.key = await secret.text()
      }
      if (!Object.keys(body).length) {
        error.value = 'Choose files or change tags before previewing.'
        return
      }
      if (editing.value) await apiService.updateRecord(resource, editing.value.id, body)
      else await apiService.createRecord(resource, body)
    }
    edit()
    await refresh()
  } catch (err) {
    if (isCancel(err)) return
    const code = isAxiosError(err) && err.response?.data?.kingCode
    error.value = code === 'TLS_IN_USE' ? 'Remove the listed references before deleting.'
      : code === 'INVALID_REQUEST' ? 'Check the PEM pair, validity dates, DNS names and tags.'
        : 'Change could not be verified. Refresh and check the resource before retrying.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <PageHeader
    v-if="!globalCa"
    title="TLS"
  />
  <section class="tls">
    <nav aria-label="TLS resources">
      <KButton
        v-for="resource in visible"
        :key="resource"
        :appearance="resource === kind ? 'primary' : 'secondary'"
        :disabled="busy"
        @click="selectTab(resource)"
      >
        {{ labels[resource] }}
      </KButton>
    </nav>
    <p
      v-if="error"
      role="alert"
    >
      {{ error }}
    </p>
    <KCard
      v-if="editing !== undefined"
      :title="editing ? 'Edit ' + editing.id : 'Create · ' + labels[kind]"
    >
      <form @submit.prevent="change()">
        <template v-if="kind === 'snis'">
          <label>
            Hostname<input
              v-model.trim="name"
              required
              type="text"
            >
          </label>
          <label>
            Certificate
            <select
              v-model="parent"
              required
            >
              <option
                disabled
                value=""
              >
                Choose a certificate
              </option>
              <option
                v-for="row in rows.certificates"
                :key="row.id"
                :value="row.id"
              >
                {{ row.certificate_info?.dns_names?.join(', ') }} · {{ row.id }}
              </option>
            </select>
          </label>
        </template>
        <template v-else>
          <p v-if="editing">
            Leave files empty to keep existing material.
          </p>
          <label>
            Certificate (PEM)<input
              ref="cert"
              :required="!editing"
              type="file"
            >
          </label>
          <label v-if="kind === 'certificates'">
            Private key (PEM)<input
              ref="key"
              :required="!editing"
              type="file"
            >
          </label>
        </template>
        <label>
          Tags (comma separated)<input
            v-model="tags"
            type="text"
          >
        </label>
        <nav>
          <KButton
            :disabled="busy"
            type="submit"
          >
            Preview changes
          </KButton>
          <KButton
            appearance="secondary"
            :disabled="busy"
            type="button"
            @click="edit()"
          >
            Cancel
          </KButton>
        </nav>
      </form>
    </KCard>
    <template v-else>
      <nav>
        <KButton
          v-if="can('create')"
          :disabled="busy"
          @click="edit(null)"
        >
          Create
        </KButton>
        <KButton
          appearance="secondary"
          :disabled="busy"
          @click="refresh"
        >
          Refresh
        </KButton>
      </nav>
      <p
        v-if="!rows[kind].length && !error"
        role="status"
      >
        {{ loading ? 'Loading…' : 'No resources found.' }}
      </p>
      <KCard
        v-for="row in rows[kind]"
        :key="row.id"
        :title="row.name || row.id"
      >
        <p v-if="row.certificate">
          {{ row.id }} → {{ row.certificate.id }}
        </p>
        <template v-if="row.certificate_info?.sha256">
          <p>SHA-256 <code>{{ row.certificate_info.sha256 }}</code></p>
          <p>{{ row.certificate_info.not_before }} – {{ row.certificate_info.not_after }}</p>
          <p v-if="row.certificate_info.dns_names">
            DNS · {{ row.certificate_info.dns_names.join(', ') }}
          </p>
        </template>
        <p v-if="kind === 'certificates'">
          SNI · {{ rows.snis.filter(s => s.certificate?.id === row.id).map(s => s.name).join(', ') || '—' }}
        </p>
        <p v-if="row.tags?.length">
          Tags · {{ row.tags.join(', ') }}
        </p>
        <nav>
          <KButton
            v-if="kind !== 'snis' && can('get') && validRecordId(row.id)"
            appearance="secondary"
            :disabled="busy"
            :to="globalCa ? guiBase + 'ca-certificates/' + row.id : detailLink(kind, row.id)"
          >
            View details
          </KButton>
          <KButton
            v-if="can('update')"
            appearance="secondary"
            :disabled="busy"
            @click="edit(row)"
          >
            Edit
          </KButton>
          <KButton
            v-if="can('delete')"
            appearance="danger"
            :disabled="busy"
            @click="change(row)"
          >
            Delete
          </KButton>
        </nav>
      </KCard>
    </template>
  </section>
</template>

<style scoped>
.tls, form, label { display: grid; gap: 12px; min-width: 0; overflow-wrap: anywhere; }
nav { display: flex; flex-wrap: wrap; gap: 8px; }
select, input { box-sizing: border-box; width: 100%; min-height: 40px; padding: 8px; }
[role="alert"] { color: #a12222; }
</style>
