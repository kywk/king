<script setup lang="ts">
import { computed, ref } from 'vue'
import { KButton } from '@kong/kongponents'
import { AccessError, dirty, request, saving, slug } from './session'

interface Binding {
  id: string
  name: string
  granted: boolean
}

interface Target {
  slug: string
  displayName: string
  isProduction: boolean
  exists: boolean
  enabled: boolean
  people: Binding[]
  groups: Binding[]
}

type Change = { slug: string, enabled: boolean } & (
  { kind: 'environment', displayName: string } |
  { kind: 'group' | 'person', id: string }
)

const base = '/api/environments/' + slug + '/governance'
const dialog = ref<HTMLDialogElement>()
const targets = ref<Target[]>([])
const selected = ref('')
const target = computed(() => targets.value.find(t => t.slug === selected.value))
const name = ref('')
const enabled = ref(false)
const busy = ref(false)
const error = ref('')
const preview = ref<{ previewId: string, expiresAt: string, diff: Change }>()
const sections = computed(() => [
  { kind: 'group', title: 'Group mappings', rows: target.value?.groups },
  { kind: 'person', title: 'Individual grants', rows: target.value?.people },
] as const)

function select() {
  name.value = target.value?.displayName || ''
  enabled.value = !!target.value?.enabled
  error.value = ''
}

async function run(change?: Change) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  const proof = preview.value
  preview.value = undefined
  try {
    if (!change) {
      targets.value = []
      targets.value = (await (await request(base)).json()).data
      selected.value = targets.value.find(t => t.slug === selected.value)?.slug || slug
      select()
    } else if (proof) {
      const result = await (await request(base, 'POST', JSON.stringify(change), proof.previewId)).json()
      targets.value = []
      window.alert('Change saved. Audit request ID ' + result.requestId)
      location.reload()
    } else {
      preview.value = await (await request(base + '/previews', 'POST', JSON.stringify(change))).json()
    }
  } catch (err) {
    if (err instanceof AccessError && [401, 403].includes(err.status)) {
      targets.value = []
      location.reload()
    }
    error.value = err instanceof AccessError && err.status === 409
      ? 'Keep a direct administrator in every enabled environment and a deployment manager with access. If the policy or preview changed, refresh and preview again.'
      : 'Could not verify the change. Refresh the list and check the audit trail before retrying.'
  } finally {
    busy.value = false
  }
}

function open() {
  dialog.value?.showModal()
  run()
}
</script>

<template>
  <KButton
    size="small"
    :disabled="busy || dirty || saving"
    @click="open"
  >
    King governance
  </KButton>
  <Teleport to="body">
    <dialog
      ref="dialog"
      aria-label="King governance"
      @close="preview = undefined"
    >
      <header>
        <h2>King governance</h2>
        <KButton
          appearance="secondary"
          size="small"
          @click="dialog?.close()"
        >
          Close
        </KButton>
      </header>
      <p
        v-if="busy"
        role="status"
      >
        Checking access…
      </p>
      <p
        v-if="error"
        role="alert"
      >
        {{ error }}
      </p>
      <KButton
        v-if="error"
        :disabled="busy"
        @click="run()"
      >
        Refresh
      </KButton>
      <template v-if="target && !busy">
        <p>Connections and production status are fixed by deployment policy.</p>
        <select
          v-model="selected"
          aria-label="Managed environment"
          :disabled="!!preview"
          @change="select"
        >
          <option
            v-for="item in targets"
            :key="item.slug"
            :value="item.slug"
          >
            {{ item.slug }} · {{ item.displayName || 'New' }} · {{ item.enabled ? 'Enabled' : 'Disabled' }}{{ item.isProduction ? ' · Production' : '' }}
          </option>
        </select>
        <article v-if="preview">
          <h3>Review {{ target.isProduction ? 'production' : 'environment' }} change · {{ target.slug }}</h3>
          <p v-if="preview.diff.kind === 'environment'">
            {{ target.displayName || 'New environment' }} → {{ preview.diff.displayName }}
            · {{ preview.diff.enabled ? 'Enabled' : 'Disabled' }}
          </p>
          <p v-else>
            {{ preview.diff.enabled ? 'Grant' : 'Revoke' }} Administrator · {{ preview.diff.kind }} · {{ preview.diff.id }}
          </p>
          <p>Confirm before {{ new Date(preview.expiresAt).toLocaleTimeString() }}. The page will reload.</p>
          <footer>
            <KButton
              appearance="secondary"
              @click="preview = undefined"
            >
              Cancel
            </KButton>
            <KButton @click="run(preview.diff)">
              Confirm change
            </KButton>
          </footer>
        </article>
        <template v-else>
          <form @submit.prevent="run({ kind: 'environment', slug: selected, displayName: name, enabled })">
            <label>
              Display name <input
                v-model.trim="name"
                required
                maxlength="128"
              >
            </label>
            <label>
              <input
                v-model="enabled"
                type="checkbox"
                :disabled="!target.exists"
              > Enabled
            </label>
            <KButton
              type="submit"
              :disabled="!name || (name === target.displayName && enabled === target.enabled)"
            >
              Preview {{ target.exists ? 'update' : 'creation' }}
            </KButton>
          </form>
          <p v-if="!target.exists">
            Create the disabled environment, grant a direct administrator, then enable it.
          </p>
          <template v-else>
            <p>Each grant gives Administrator access. Other grants remain effective when one is revoked.</p>
            <article
              v-for="section in sections"
              :key="section.kind"
            >
              <h3>{{ section.title }}</h3>
              <p v-if="!section.rows?.length">
                No approved entries.
              </p>
              <div
                v-for="row in section.rows"
                :key="row.id"
                class="binding"
              >
                <span>{{ row.name }} {{ section.kind === 'person' ? '#' + row.id : '' }} · {{ row.granted ? 'Granted' : 'No grant' }}</span>
                <KButton
                  size="small"
                  appearance="secondary"
                  @click="run({ kind: section.kind, slug: selected, id: row.id, enabled: !row.granted })"
                >
                  Preview {{ row.granted ? 'revoke' : 'grant' }}
                </KButton>
              </div>
            </article>
          </template>
        </template>
      </template>
    </dialog>
  </Teleport>
</template>

<style scoped lang="scss">
dialog {
  width: min(680px, 94vw);
  max-height: 85vh;
  margin: auto;
  padding: 24px;
  overflow: auto;
  overflow-wrap: anywhere;
  border: 0;
  border-radius: $kui-border-radius-30;
  color: $kui-color-text;
  background: $kui-color-background;
  line-height: 1.6;

  &::backdrop {
    background: rgb(0 0 0 / 45%);
  }
}

header, form, footer, .binding, label {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  justify-content: space-between;
  margin: 8px 0;
}

article {
  border-top: 1px solid $kui-color-border;
  padding-top: 12px;
  margin-top: 16px;
}

select, input[type="text"], input:not([type]) {
  height: 40px;
  max-width: 100%;
  padding: 0 8px;
  border: 1px solid $kui-color-border;
  border-radius: $kui-border-radius-20;
}

select {
  width: 100%;
}

[role="alert"] {
  color: $kui-color-text-danger;
}
</style>
