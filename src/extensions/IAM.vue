<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { KButton, KCard, KInput } from '@kong/kongponents'
import { isCancel } from 'axios'
import { apiService } from '@/services/apiService'
import { saving } from './session'

const labels = {
  team: 'Teams', admin: 'Administrators', user: 'RBAC users', role: 'RBAC roles',
  group: 'Groups', membership: 'Memberships', mapping: 'Group mappings',
  grant: 'Role assignments', permission: 'Endpoint permissions',
}
type Kind = keyof typeof labels
interface Row {
  kind: Kind
  id: string
  name?: string
  source?: string
  target?: string
  endpoint?: string
  action?: string
}
const sources: Partial<Record<Kind, Kind[]>> = {
  membership: ['admin', 'user'], mapping: ['group'],
  grant: ['team', 'group', 'admin', 'user'], permission: ['role'],
}
const targets: Partial<Record<Kind, Kind[]>> = {
  membership: ['team', 'group'], mapping: ['team'], grant: ['role'],
}
const rows = ref<Row[]>([])
const kind = ref<Kind>('team')
const name = ref('')
const source = ref('')
const target = ref('')
const endpoint = ref('/services')
const action = ref('read')
const loading = ref(false)
const error = ref('')
const busy = computed(() => loading.value || saving.value)
const selected = computed(() => rows.value.filter(row => row.kind === kind.value))
const byId = computed(() => new Map(rows.value.map(row => [row.id, row])))
const referenced = computed(() => new Set(rows.value.flatMap(row => [row.source, row.target])))
const options = (kinds?: Kind[]) => rows.value.filter(row => kinds?.includes(row.kind))
const describe = (id?: string) => id && byId.value.get(id)?.name
function reset() {
  name.value = source.value = target.value = ''
}
watch(kind, reset)

function payload() {
  if (kind.value === 'permission') return { kind: kind.value, source: source.value, endpoint: endpoint.value, action: action.value }
  if (sources[kind.value]) return { kind: kind.value, source: source.value, target: target.value }
  return { kind: kind.value, name: name.value }
}

async function run(operation: 'load' | 'create' | 'delete', id = '') {
  if (busy.value) return
  loading.value = true
  error.value = ''
  try {
    if (operation === 'create') await apiService.createRecord('iam', payload())
    if (operation === 'delete') await apiService.deleteRecord('iam', id)
    reset()
    rows.value = (await apiService.get<{ data: Row[] }>('iam')).data.data
      .sort((a, b) => (a.name || a.id).localeCompare(b.name || b.id))
  } catch (err) {
    if (!isCancel(err)) {
      rows.value = []
      error.value = 'Unable to verify access or changes. Refresh before retrying.'
    }
  } finally {
    loading.value = false
  }
}
onMounted(() => run('load'))
</script>

<template>
  <KCard title="Teams and access · Simulation">
    <p>Global across all workspaces. King and linked grants are excluded. Revoke dependent assignments before deleting an identity.</p>
    <div class="controls">
      <select
        v-model="kind"
        aria-label="Access category"
        :disabled="busy"
      >
        <option
          v-for="(label, key) in labels"
          :key="key"
          :value="key"
        >
          {{ label }}
        </option>
      </select>
      <KButton
        appearance="secondary"
        :disabled="busy"
        @click="run('load')"
      >
        Refresh
      </KButton>
    </div>
    <p
      v-if="error"
      role="alert"
    >
      {{ error }}
    </p>
    <form
      v-else
      class="controls"
      @submit.prevent="run('create')"
    >
      <KInput
        v-if="!sources[kind]"
        v-model="name"
        :placeholder="kind === 'admin' ? 'Alias at example.test' : 'Name'"
        :disabled="busy"
        required
        pattern="[a-z][a-z0-9\-]{0,62}"
      />
      <select
        v-else
        v-model="source"
        aria-label="Assign from"
        required
        :disabled="busy"
      >
        <option value="">
          Select {{ sources[kind]?.join(' / ') }}
        </option>
        <option
          v-for="row in options(sources[kind])"
          :key="row.id"
          :value="row.id"
        >
          {{ row.kind }} · {{ row.name }}
        </option>
      </select>
      <select
        v-if="targets[kind]"
        v-model="target"
        aria-label="Assign to"
        required
        :disabled="busy"
      >
        <option value="">
          Select {{ targets[kind]?.join(' / ') }}
        </option>
        <option
          v-for="row in options(targets[kind])"
          :key="row.id"
          :value="row.id"
        >
          {{ row.kind }} · {{ row.name }}
        </option>
      </select>
      <template v-if="kind === 'permission'">
        <select
          v-model="endpoint"
          aria-label="Endpoint"
          :disabled="busy"
        >
          <option>/services</option>
          <option>/routes</option>
        </select>
        <select
          v-model="action"
          aria-label="Action"
          :disabled="busy"
        >
          <option>read</option>
          <option>create</option>
        </select>
      </template>
      <KButton
        type="submit"
        :disabled="busy"
      >
        {{ kind === 'admin' ? 'Invite administrator' : 'Add' }}
      </KButton>
    </form>
    <div
      v-for="row in selected"
      :key="row.id"
      class="controls"
    >
      <strong>{{ row.name || describe(row.source) }}</strong>
      <span v-if="row.source">→ {{ describe(row.target) || row.action + ' ' + row.endpoint }}</span>
      <code>{{ row.id }}</code>
      <KButton
        size="small"
        appearance="danger"
        :disabled="busy || referenced.has(row.id)"
        @click="run('delete', row.id)"
      >
        {{ row.source ? 'Revoke' : 'Delete' }}
      </KButton>
    </div>
  </KCard>
</template>

<style scoped lang="scss">
.controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: $kui-space-40;
  margin-top: $kui-space-50;
  overflow-wrap: anywhere;
}

select {
  height: 40px;
  max-width: 100%;
  border: 1px solid $kui-color-border;
  border-radius: $kui-border-radius-20;
  padding-inline: $kui-space-40;
}
</style>
