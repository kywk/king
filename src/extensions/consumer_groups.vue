<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { KButton, KCard, KInput } from '@kong/kongponents'
import { isCancel } from 'axios'
import { apiService } from '@/services/apiService'
import { hasCapability, saving } from './session'
import { groupResource } from './consumer_groups'

interface Row {
  id: string
  name?: string
  username?: string
  custom_id?: string
  perMinute?: number
  enabled?: boolean
}
interface Page {
  data: Row[], offset?: string, next?: string
}

const groups = ref<Row[]>([])
const consumers = ref<Row[]>([])
const members = ref<Row[]>([])
const plugins = ref<Row[]>([])
const selected = ref<Row>()
const newName = ref('')
const name = ref('')
const limit = ref('60')
const error = ref('')
const loading = ref(false)
const busy = computed(() => saving.value || loading.value)
const root = groupResource()
const plugin = 'rate-limiting-advanced'
const policy = computed(() => plugins.value.find(row => row.name === plugin))
const can = (action: string, child?: string) => hasCapability(groupResource(child) + '.' + action)
const path = (child: string) => root + '/' + selected.value!.id + '/' + child
const available = computed(() => consumers.value.filter(row => !members.value.some(member => member.id === row.id)))

async function list(resource: string) {
  const rows: Row[] = []
  const seen = new Set<string>()
  let offset: string | undefined
  do {
    const page: Page = (await apiService.findAll<Page>(resource, { size: 100, offset })).data
    rows.push(...page.data)
    offset = page.offset || (page.next && new URL(page.next, location.origin).searchParams.get('offset')) || undefined
    if ((page.next && !offset) || (offset && seen.has(offset))) throw new Error()
    if (offset) seen.add(offset)
  } while (offset)
  return rows
}

async function load(id = selected.value?.id, write?: () => Promise<{ data: Row }>) {
  if (busy.value) return
  loading.value = true
  error.value = ''
  try {
    if (write) {
      const response = await write()
      if (!id) {
        id = response.data.id
        newName.value = ''
      }
    }
    selected.value = undefined
    groups.value = await list(root)
    const current = groups.value.find(row => row.id === id) || groups.value[0]
    if (!current) return
    const base = root + '/' + current.id
    const [users, rows, settings] = await Promise.all([
      hasCapability('consumers.list') && can('create', 'consumers') ? list('consumers') : [],
      can('list', 'consumers') ? list(base + '/consumers') : [],
      can('list', 'plugins') ? list(base + '/plugins') : [],
    ])
    consumers.value = users
    members.value = rows
    plugins.value = settings
    limit.value = String(policy.value?.perMinute || 60)
    selected.value = current
    name.value = current.name || ''
  } catch (err) {
    if (!isCancel(err)) {
      selected.value = undefined
      groups.value = []
      error.value = 'Could not verify group data. Refresh before making another change.'
    }
  } finally {
    loading.value = false
  }
}

function savePolicy() {
  const body = { name: plugin, config: { identifier: 'consumer', limit: [Number(limit.value)], window_size: [60], strategy: 'local' } }
  return load(undefined, () => policy.value
    ? apiService.updateRecord(path('plugins'), policy.value.id, body)
    : apiService.createRecord(path('plugins'), body))
}

onMounted(() => load())
</script>

<template>
  <PageHeader title="Consumer Groups" />
  <section
    v-if="can('list')"
    :aria-busy="busy"
  >
    <p>Manage Gateway consumers in this workspace. Membership affects proxy traffic only.</p>
    <div class="line">
      <form
        v-if="can('create')"
        @submit.prevent="load('', () => apiService.createRecord(root, { name: newName }))"
      >
        <KInput
          v-model="newName"
          label="New group name"
          required
          pattern="[A-Za-z0-9_][A-Za-z0-9_.\-]{0,254}"
        />
        <KButton
          type="submit"
          :disabled="busy || !newName"
        >
          Create group
        </KButton>
      </form>
      <KButton
        appearance="secondary"
        :disabled="busy"
        @click="load()"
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
    <p v-else-if="!groups.length && !loading">
      No consumer groups yet.
    </p>
    <div class="layout">
      <nav aria-label="Consumer groups">
        <KButton
          v-for="row in groups"
          :key="row.id"
          :disabled="busy"
          :appearance="selected?.id === row.id ? 'primary' : 'secondary'"
          @click="load(row.id)"
        >
          {{ row.name }}
        </KButton>
      </nav>
      <article v-if="selected">
        <KCard :title="selected.name">
          <code>{{ selected.id }}</code>
          <div class="line">
            <form
              v-if="can('update')"
              @submit.prevent="load(selected.id, () => apiService.updateRecord(root, selected!.id, { name }))"
            >
              <KInput
                v-model="name"
                label="Group name"
                required
                pattern="[A-Za-z0-9_][A-Za-z0-9_.\-]{0,254}"
              />
              <KButton
                type="submit"
                :disabled="busy || !name || name === selected.name"
              >
                Rename
              </KButton>
            </form>
            <KButton
              v-if="can('delete')"
              appearance="danger"
              :disabled="busy || !!members.length || !!plugins.length"
              @click="load(selected.id, () => apiService.deleteRecord(root, selected!.id))"
            >
              Delete group
            </KButton>
          </div>
          <p v-if="members.length || plugins.length">
            Remove all members and plugins before deleting this group.
          </p>
        </KCard>
        <KCard
          v-if="can('list', 'consumers')"
          title="Members"
        >
          <div
            v-for="row in members"
            :key="row.id"
            class="line"
          >
            <strong>{{ row.username || row.custom_id || row.id }}</strong>
            <KButton
              v-if="can('delete', 'consumers')"
              size="small"
              appearance="danger"
              :disabled="busy"
              @click="load(selected.id, () => apiService.deleteRecord(path('consumers'), row.id))"
            >
              Remove
            </KButton>
          </div>
          <p v-if="!members.length">
            No members yet.
          </p>
          <template v-if="can('create', 'consumers')">
            <h3>Available consumers</h3>
            <div
              v-for="row in available"
              :key="row.id"
              class="line"
            >
              <span>{{ row.username || row.custom_id || row.id }}</span>
              <KButton
                size="small"
                appearance="secondary"
                :disabled="busy"
                @click="load(selected.id, () => apiService.createRecord(path('consumers'), { consumer: row.id }))"
              >
                Add member
              </KButton>
            </div>
          </template>
        </KCard>
        <KCard title="Group plugins">
          <p v-if="!can('list', 'plugins')">
            Group plugin support could not be verified.
          </p>
          <template v-else>
            <p
              v-for="row in plugins"
              :key="row.id"
            >
              {{ row.name }} · {{ row.enabled === false ? 'Disabled' : 'Enabled' }} · {{ row.perMinute ? row.perMinute + ' requests per minute' : 'Read only' }}
            </p>
            <div class="line">
              <form
                v-if="(!policy || policy.perMinute) && can(policy ? 'update' : 'create', 'plugins')"
                @submit.prevent="savePolicy"
              >
                <KInput
                  v-model="limit"
                  label="Rate Limiting Advanced · requests per consumer per minute"
                  type="number"
                  min="1"
                  max="1000000"
                  required
                />
                <KButton
                  type="submit"
                  :disabled="busy || Number(limit) === policy?.perMinute"
                >
                  {{ policy ? 'Update limit' : 'Apply limit' }}
                </KButton>
              </form>
              <KButton
                v-if="policy?.perMinute && can('delete', 'plugins')"
                appearance="danger"
                :disabled="busy"
                @click="load(selected.id, () => apiService.deleteRecord(path('plugins'), policy!.id))"
              >
                Remove plugin
              </KButton>
            </div>
          </template>
        </KCard>
      </article>
    </div>
  </section>
</template>

<style scoped lang="scss">
section, article, nav, .layout {
  display: grid;
  align-content: start;
  gap: $kui-space-60;
  overflow-wrap: anywhere;
}

.layout {
  grid-template-columns: minmax(160px, 1fr) minmax(0, 3fr);
}

form, .line {
  display: flex;
  align-items: flex-end;
  gap: $kui-space-50;
  flex-wrap: wrap;
}

.line {
  justify-content: space-between;
  margin-block: $kui-space-40;
}

@media (max-width: 760px) {
  .layout {
    grid-template-columns: 1fr;
  }
}
</style>
