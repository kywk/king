<template>
  <section
    v-if="available.length"
    class="credentials"
  >
    <h3>Credentials &amp; ACL</h3>
    <label>
      Type
      <select
        v-model="kind"
        :disabled="saving || !!editing"
      >
        <option value="">Choose a credential type</option>
        <option
          v-for="type in available"
          :key="type"
          :value="type"
        >
          {{ type }}
        </option>
      </select>
    </label>
    <KAlert
      v-if="error"
      appearance="danger"
    >
      {{ error }}
    </KAlert>
    <template v-if="kind && !loading && loaded">
      <form
        v-if="editing"
        @submit.prevent="submit"
      >
        <p v-if="kind !== 'acls'">
          Use synthetic values only. Leave private fields blank to keep existing values when editing.
        </p>
        <KInput
          v-for="field in fields[kind]"
          :key="field"
          v-model="values[field]"
          :label="field === 'redirect_uris' ? 'Redirect URIs (comma separated)' : field"
          :type="privateFields.has(field) ? 'password' : 'text'"
          :show-password-mask-toggle="false"
          :required="!editing.id || !privateFields.has(field)"
          autocomplete="new-password"
        />
        <KButton
          type="submit"
          :disabled="saving"
        >
          Save
        </KButton>
        <KButton
          type="button"
          appearance="secondary"
          :disabled="saving"
          @click="close"
        >
          Cancel
        </KButton>
      </form>
      <template v-else>
        <KButton
          v-if="can('create')"
          :disabled="saving"
          @click="edit({})"
        >
          Add {{ kind }}
        </KButton>
        <KBadge v-else>
          Read only
        </KBadge>
        <p v-if="!rows.length">
          No entries
        </p>
        <div
          v-for="row in rows"
          :key="row.id"
          class="entry"
        >
          <strong>{{ row.group || row.username || row.name || row.algorithm }}</strong>
          <code>{{ row.id }}</code>
          <KButton
            v-if="can('update')"
            :disabled="saving"
            appearance="secondary"
            @click="edit(row)"
          >
            Edit
          </KButton>
          <KButton
            v-if="can('delete')"
            :disabled="saving"
            appearance="danger"
            @click="revoke(row.id)"
          >
            Revoke
          </KButton>
        </div>
        <KButton
          v-if="offset"
          appearance="secondary"
          @click="load(offset)"
        >
          Load more
        </KButton>
      </template>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { apiService } from '@/services/apiService'
import { environment, hasCapability, saving } from '@/extensions/session'

const props = defineProps<{ consumer: string }>()
const fields: Record<string, string[]> = {
  'basic-auth': ['username', 'password'],
  'key-auth': ['key'],
  'hmac-auth': ['username', 'secret'],
  jwt: ['algorithm', 'key', 'secret'],
  oauth2: ['name', 'client_id', 'client_secret', 'redirect_uris'],
  acls: ['group'],
}
const privateFields = new Set(['password', 'key', 'secret', 'client_secret'])
type Row = Record<string, string> & { id: string }
const available = computed(() => Object.keys(fields).filter(type => hasCapability(type + '.list')))
const kind = ref('')
const can = (action: string) => hasCapability(kind.value + '.' + action)
const collection = computed(() => 'consumers/' + props.consumer + '/' + kind.value)
const editing = ref<Partial<Row>>()
const values = ref<Record<string, string>>({})
const rows = ref<Row[]>([])
const offset = ref('')
const error = ref('')
const loading = ref(false)
const loaded = ref(false)

function close() {
  editing.value = undefined
  values.value = {}
  error.value = ''
}

function edit(row: Partial<Row>) {
  close()
  editing.value = row
  for (const field of fields[kind.value]) {
    const value = row[field]
    values.value[field] = Array.isArray(value) ? value.join(', ') : value || (field === 'algorithm' ? 'HS256' : '')
  }
}

async function load(cursor = '') {
  const path = collection.value
  loading.value = true
  error.value = ''
  loaded.value = false
  try {
    const { data } = await apiService.findAll<{ data: Row[], offset?: string }>(path, { size: 50, offset: cursor || undefined })
    if (path === collection.value) {
      rows.value = cursor ? rows.value.concat(data.data) : data.data
      offset.value = data.offset || ''
      loaded.value = true
    }
  } catch {
    if (path === collection.value) error.value = 'Could not load entries. Check that the plugin is loaded.'
  } finally {
    if (path === collection.value) loading.value = false
  }
}

watch(kind, () => {
  close()
  if (kind.value) load()
})

async function submit() {
  const body: Record<string, unknown> = {}
  for (const [field, value] of Object.entries(values.value)) {
    if (privateFields.has(field) && !value) continue
    body[field] = field === 'redirect_uris' ? value.split(',').map(uri => uri.trim()) : value
  }
  if (!Object.keys(body).length) {
    error.value = 'Enter a replacement value.'
    return
  }
  try {
    if (editing.value?.id) await apiService.updateRecord(collection.value, editing.value.id, body)
    else await apiService.createRecord(collection.value, body)
    close()
    await load()
  } catch {
    error.value = 'Change was not confirmed. Check values and permissions.'
  } finally {
    for (const field of privateFields) delete values.value[field]
  }
}

async function revoke(id: string) {
  if (!environment.value?.isProduction && !window.confirm('Revoke ' + id + '?')) return
  try {
    await apiService.deleteRecord(collection.value, id)
    await load()
  } catch {
    error.value = 'Revocation was not confirmed.'
  }
}
</script>

<style scoped>
.credentials, form {
  display: grid;
  gap: 16px;
  justify-items: start;
  margin-top: 24px;
}

.entry {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
}
</style>
