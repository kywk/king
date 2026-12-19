<script setup lang="ts">
import { isCancel, isAxiosError } from 'axios'
import { computed, onMounted, ref, watch } from 'vue'
import { apiService } from '@/services/apiService'
import { useRoute, useRouter } from 'vue-router'
import { detailLink, validRecordId } from './resources/detailRoutes'
import { hasCapability, saving } from './session'

const labels = { keys: 'Keys', 'key-sets': 'Key Sets', vaults: 'Vaults' }
type Kind = keyof typeof labels
interface Row {
  id: string
  name?: string
  kid?: string
  set?: { id: string }
  format?: 'JWK' | 'PEM'
  private_present?: boolean
  prefix?: string
  sample?: boolean
  tags?: string[]
}
interface Page {
  data: Row[], offset?: string, next?: string
}

const route = useRoute()
const router = useRouter()
const kind = computed<Kind>(() => {
  const tab = route.query.tab
  return tab === 'vaults' || tab === 'key-sets' ? tab : 'keys'
})
watch(kind, () => edit())

function selectTab(tab: Kind) {
  if (tab === kind.value) edit()
  else router.push({ query: { tab } })
}

const empty = (): Record<Kind, Row[]> => ({ keys: [], 'key-sets': [], vaults: [] })
const rows = ref(empty())
const editing = ref<Row | null>()
const name = ref('')
const parent = ref('')
const kid = ref('')
const tags = ref('')
const format = ref<'JWK' | 'PEM'>('JWK')
const publicFile = ref<HTMLInputElement>()
const secretFile = ref<HTMLInputElement>()
const result = ref('')
const error = ref('')
const loading = ref(false)
const busy = computed(() => loading.value || saving.value)
const can = (action: string) => hasCapability(kind.value + '.' + action)

async function list(resource: Kind) {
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
  result.value = ''
  loading.value = true
  error.value = ''
  try {
    const [keys, sets, vaults] = await Promise.all([list('keys'), list('key-sets'), list('vaults')])
    rows.value = { keys, 'key-sets': sets, vaults }
  } catch {
    rows.value = empty()
    error.value = 'Unable to reload resources. Refresh before making changes.'
  } finally {
    loading.value = false
  }
}
onMounted(refresh)

function edit(row?: Row | null) {
  editing.value = row
  tags.value = row?.tags?.join(', ') || ''
  name.value = row?.prefix || row?.name || ''
  parent.value = row?.set?.id || ''
  kid.value = row?.kid || ''
  format.value = row?.format || 'JWK'
  error.value = ''
  result.value = ''
}

async function probe(row: Row) {
  loading.value = true
  error.value = ''
  result.value = ''
  try {
    const response = await apiService.get<{ resolved: boolean }>('king-demo/vault/' + row.prefix)
    if (!response.data.resolved) throw new Error()
    result.value = row.prefix + ' · Reference resolved'
  } catch (err) {
    error.value = isAxiosError(err) && err.response?.status === 404
      ? 'Reference unavailable. Check the vault and KING_T17_SAMPLE on Kong.'
      : 'Kong could not verify the reference.'
  } finally {
    loading.value = false
  }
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
      if (resource === 'vaults') {
        if (!editing.value) Object.assign(body, { name: 'env', prefix: name.value, config: { prefix: 'KING_T17_' } })
      } else if (name.value !== (editing.value?.name || '')) {
        body.name = name.value || null
      }
      if (resource === 'keys') {
        if (kid.value !== editing.value?.kid) body.kid = kid.value
        if (parent.value !== (editing.value?.set?.id || '')) body.set = parent.value ? { id: parent.value } : null
        const secret = secretFile.value?.files?.[0]
        const pub = publicFile.value?.files?.[0]
        if (format.value === 'PEM' && !!pub !== !!secret) {
          error.value = 'Choose both PEM files to replace a key.'
          return
        }
        if (secret && pub) body.pem = { public_key: await pub.text(), private_key: await secret.text() }
        else if (secret) body.jwk = await secret.text()
      }
      if (!Object.keys(body).length) {
        error.value = 'Make a change before previewing.'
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
    error.value = code === 'RESOURCE_IN_USE' ? 'Remove the listed references before deleting.'
      : code === 'INVALID_REQUEST' ? 'Check the key format, matching kid, set membership, prefix and tags.'
        : 'Change could not be verified. Refresh and check the resource before retrying.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <PageHeader title="Keys &amp; Vaults" />
  <section class="secrets">
    <nav aria-label="Keys &amp; Vaults resources">
      <KButton
        v-for="(label, resource) in labels"
        :key="resource"
        :appearance="resource === kind ? 'primary' : 'secondary'"
        :disabled="busy"
        @click="selectTab(resource)"
      >
        {{ label }}
      </KButton>
    </nav>
    <p
      v-if="error"
      role="alert"
    >
      {{ error }}
    </p>
    <p
      v-if="result"
      role="status"
    >
      {{ result }}
    </p>
    <KCard
      v-if="editing !== undefined"
      :title="editing ? 'Edit ' + editing.id : 'Create · ' + labels[kind]"
    >
      <form @submit.prevent="change()">
        <label>
          {{ kind === 'vaults' ? 'Vault prefix' : 'Name' }}
          <input
            v-model.trim="name"
            :disabled="kind === 'vaults' && !!editing"
            :required="kind !== 'keys'"
            type="text"
          >
        </label>
        <p v-if="kind === 'vaults'">
          Environment backend · KING_T17_SAMPLE → {vault://{{ name }}/sample}
        </p>
        <template v-if="kind === 'keys'">
          <label>
            Key ID (kid)<input
              v-model.trim="kid"
              required
              type="text"
            >
          </label>
          <label>
            Key Set
            <select v-model="parent">
              <option value="">No set</option>
              <option
                v-for="row in rows['key-sets']"
                :key="row.id"
                :value="row.id"
              >
                {{ row.name }} · {{ row.id }}
              </option>
            </select>
          </label>
          <label>
            Format
            <select
              v-model="format"
              :disabled="!!editing"
            >
              <option>JWK</option>
              <option>PEM</option>
            </select>
          </label>
          <p>RSA (2048–8192 bit) or EC P-256. JWK must include the matching kid.</p>
          <p v-if="editing">
            Leave files empty to keep the current material.
          </p>
          <label v-if="format === 'PEM'">
            Public key (PEM)<input
              ref="publicFile"
              :required="!editing"
              type="file"
            >
          </label>
          <label :key="format">
            {{ format === 'PEM' ? 'Private key (PEM)' : 'JWK file' }}
            <input
              ref="secretFile"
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
        :title="row.prefix || row.name || row.kid || row.id"
      >
        <p>{{ row.id }}</p>
        <template v-if="kind === 'keys'">
          <p>{{ row.kid }} · {{ row.format }} · Private key {{ row.private_present ? '••••••' : '—' }}</p>
          <p>Key Set · {{ rows['key-sets'].find(set => set.id === row.set?.id)?.name || row.set?.id || 'None' }}</p>
        </template>
        <p v-if="kind === 'key-sets'">
          Members · {{ rows.keys.filter(key => key.set?.id === row.id).map(key => key.kid).join(', ') || 'None' }}
        </p>
        <template v-if="kind === 'vaults'">
          <p v-if="row.sample">
            env · {vault://{{ row.prefix }}/sample}
          </p>
          <p v-else>
            Outside the synthetic environment scope
          </p>
          <KButton
            v-if="row.sample && hasCapability('king-demo.read')"
            :disabled="busy"
            @click="probe(row)"
          >
            Check reference
          </KButton>
        </template>
        <p v-if="row.tags?.length">
          Tags · {{ row.tags.join(', ') }}
        </p>
        <nav>
          <KButton
            v-if="can('get') && validRecordId(row.id)"
            appearance="secondary"
            :disabled="busy"
            :to="detailLink(kind, row.id)"
          >
            View details
          </KButton>
          <KButton
            v-if="(kind !== 'vaults' || row.sample) && can('update')"
            appearance="secondary"
            :disabled="busy"
            @click="edit(row)"
          >
            Edit
          </KButton>
          <KButton
            v-if="(kind !== 'vaults' || row.sample) && can('delete')"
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
.secrets, form, label { display: grid; gap: 12px; min-width: 0; overflow-wrap: anywhere; }
nav { display: flex; flex-wrap: wrap; gap: 8px; }
select, input { box-sizing: border-box; width: 100%; min-height: 40px; padding: 8px; }
[role="alert"] { color: #a12222; }
</style>
