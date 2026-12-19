<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { KButton, KCard, KInput } from '@kong/kongponents'
import { isCancel } from 'axios'
import { apiService } from '@/services/apiService'
import SessionControls from './SessionControls.vue'
import IAM from './IAM.vue'
import TLS from './TLS.vue'
import { hasCapability, saving } from './session'
import { workspaces, type Workspace } from './workspaces'

const rows = ref<Workspace[]>([])
const name = ref('')
const error = ref('')
const loading = ref(false)

async function refresh(remove?: Workspace, create = false) {
  if (loading.value || saving.value || !hasCapability('workspaces.list')) return
  loading.value = true
  error.value = ''
  try {
    if (remove) {
      await apiService.deleteRecord('workspaces', remove.id)
      workspaces.value = workspaces.value.filter(row => row.id !== remove.id)
    } else if (create) {
      await apiService.createRecord('workspaces', { name: name.value })
      name.value = ''
    }
    rows.value = (await apiService.get<{ data: Workspace[] }>('workspaces')).data.data
  } catch (err) {
    if (!isCancel(err)) error.value = 'Unable to verify workspaces. Reload and check before retrying.'
  } finally {
    loading.value = false
  }
}

onMounted(() => refresh())
</script>

<template>
  <main>
    <h1>Workspaces</h1>
    <SessionControls entrance />
    <p v-if="!workspaces.length">
      No workspace access. Ask an administrator for a workspace grant.
    </p>
    <KCard
      v-if="hasCapability('workspaces.list')"
      title="Global workspace administration"
    >
      <p>Creating a workspace does not grant access to its data. Deleting a workspace affects all its users.</p>
      <form
        v-if="hasCapability('workspaces.create')"
        @submit.prevent="refresh(undefined, true)"
      >
        <KInput
          v-model="name"
          label="Workspace name"
          placeholder="team-name"
          required
          pattern="[a-z][a-z0-9\-]{0,62}"
        />
        <KButton
          type="submit"
          :disabled="loading || saving || !name || name === 'default'"
        >
          Create workspace
        </KButton>
      </form>
      <p
        v-if="error"
        role="alert"
      >
        {{ error }}
      </p>
      <div
        v-for="row in rows"
        :key="row.id"
        class="row"
      >
        <strong>{{ row.name }}</strong>
        <code>{{ row.id }}</code>
        <KButton
          v-if="row.name !== 'default' && hasCapability('workspaces.delete')"
          appearance="danger"
          size="small"
          :disabled="loading || saving"
          @click="refresh(row)"
        >
          Delete
        </KButton>
      </div>
    </KCard>
    <IAM v-if="hasCapability('iam.list')" />
    <section v-if="hasCapability('ca_certificates.list')">
      <h2>Global CA certificates</h2>
      <p>Changes affect every workspace in this environment.</p>
      <TLS global-ca />
    </section>
  </main>
</template>

<style scoped lang="scss">
main {
  max-width: 800px;
  margin: 4vh auto;
  padding: $kui-space-70;
  display: grid;
  gap: $kui-space-70;
}

form, .row {
  display: flex;
  align-items: end;
  flex-wrap: wrap;
  gap: $kui-space-50;
  padding-block: $kui-space-40;
  overflow-wrap: anywhere;
}

.row {
  align-items: center;
  border-top: 1px solid $kui-color-border;
}
</style>
