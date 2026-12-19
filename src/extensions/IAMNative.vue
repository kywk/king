<script setup lang="ts">
import { computed, ref } from 'vue'
import { KButton } from '@kong/kongponents'
import { apiService } from '@/services/apiService'
import { workspaceId, workspaces } from './workspaces'

const categories = { admins: 'Administrators', groups: 'Groups', users: 'RBAC users', roles: 'RBAC roles' }
const statuses = ['Approved', 'Pending', 'Rejected', 'Revoked', 'Invited', 'Unverified']
interface Entry {
  id: string
  name?: string
  status?: number
  enabled?: boolean
}
const dialog = ref<HTMLDialogElement>()
const workspace = computed(() => workspaces.value.find(row => row.id === workspaceId))
const kind = ref<keyof typeof categories>('admins')
const rows = ref<Entry[]>([])
const loading = ref(false)
const failed = ref(false)
const next = ref('')
const history = ref<string[]>([''])

async function load(pages = ['']) {
  if (loading.value) return
  loading.value = true
  failed.value = false
  rows.value = []
  next.value = ''
  try {
    const cursor = pages[pages.length - 1]
    const { data } = await apiService.get<{ data: Entry[], cursor?: string }>(
      'iam-native/' + kind.value, { params: cursor ? { cursor } : {} },
    )
    history.value = pages
    rows.value = data.data
    next.value = data.cursor || ''
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
function open() {
  dialog.value?.showModal()
  load()
}
</script>

<template>
  <KButton
    v-if="workspace"
    size="small"
    appearance="secondary"
    @click="open"
  >
    IAM · Read only
  </KButton>
  <Teleport to="body">
    <dialog
      ref="dialog"
      aria-labelledby="native-iam-title"
    >
      <h2 id="native-iam-title">
        Kong Enterprise IAM · Read only
      </h2>
      <p>Workspace · {{ workspace?.name }} ({{ workspaceId }})</p>
      <div class="tools">
        <select
          v-model="kind"
          aria-label="Kong IAM directory"
          :disabled="loading"
          @change="load()"
        >
          <option
            v-for="(label, value) in categories"
            :key="value"
            :value="value"
          >
            {{ label }}
          </option>
        </select>
        <KButton
          appearance="secondary"
          :disabled="loading"
          @click="load()"
        >
          Refresh
        </KButton>
      </div>
      <p
        v-if="failed"
        role="alert"
      >
        Directory unavailable. Check workspace access and upstream permissions.
      </p>
      <p v-else-if="loading">
        Loading…
      </p>
      <template v-else>
        <table>
          <thead>
            <tr>
              <th>Name</th>
              <th>ID</th>
              <th v-if="kind === 'admins' || kind === 'users'">
                Status
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="row in rows"
              :key="row.id"
            >
              <td>{{ row.name || '—' }}</td>
              <td><code>{{ row.id }}</code></td>
              <td v-if="kind === 'admins'">
                {{ row.status === undefined ? '—' : statuses[row.status] }}
              </td>
              <td v-if="kind === 'users'">
                {{ row.enabled === undefined ? '—' : row.enabled ? 'Enabled' : 'Disabled' }}
              </td>
            </tr>
          </tbody>
        </table>
        <p v-if="!rows.length">
          No entries
        </p>
        <div class="tools">
          <KButton
            appearance="secondary"
            :disabled="history.length === 1"
            @click="load(history.slice(0, -1))"
          >
            Previous
          </KButton>
          Page {{ history.length }}
          <KButton
            appearance="secondary"
            :disabled="!next"
            @click="load([...history, next])"
          >
            Next
          </KButton>
        </div>
      </template>
      <form method="dialog">
        <KButton type="submit">
          Close
        </KButton>
      </form>
    </dialog>
  </Teleport>
</template>

<style scoped lang="scss">
dialog {
  width: min(94vw, 760px);
  max-height: 85vh;
  margin: auto;
  padding: $kui-space-70;
  border: 1px solid $kui-color-border;
  border-radius: $kui-border-radius-20;
  overflow-wrap: anywhere;
}

dialog::backdrop {
  background: rgb(0 0 0 / 40%);
}

.tools {
  display: flex;
  align-items: center;
  gap: $kui-space-40;
  margin-block: $kui-space-50;
}

select {
  height: 32px;
  border: 1px solid $kui-color-border;
  border-radius: $kui-border-radius-20;
  padding-inline: $kui-space-40;
}

table {
  width: 100%;
  text-align: left;
}

td, th {
  padding: $kui-space-30;
  border-bottom: 1px solid $kui-color-border;
}
</style>
