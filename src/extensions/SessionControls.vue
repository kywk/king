<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import GovernancePanel from './GovernancePanel.vue'
import AuditEvents from './AuditEvents.vue'
import { KButton } from '@kong/kongponents'
import { AccessError, dirty, readOnly, rootUnavailable, saving, environment, environmentLabel, environments, hasCapability, logout, pageSizes, savePageSize, session } from './session'
import { workspaceId, workspaces } from './workspaces'

function switchWorkspace(event: Event) {
  const select = event.target as HTMLSelectElement
  const id = select.value
  select.value = workspaceId ?? ''
  if (saving.value || busy.value || (dirty.value && !window.confirm('Discard unsaved changes and switch workspaces?'))) return
  location.assign('/' + environment.value?.slug + '/' + (id ? 'workspaces/' + id + '/' : ''))
}

defineProps<{ entrance?: boolean }>()
const compact = window.matchMedia('(max-width: 960px)')
const narrow = ref(compact.matches)
function resize() {
  narrow.value = compact.matches
}
compact.addEventListener('change', resize)
onUnmounted(() => compact.removeEventListener('change', resize))

const busy = ref(false)
const error = ref('')

function switchEnvironment(event: Event) {
  const select = event.target as HTMLSelectElement
  const target = environments.value.find(env => env.slug === select.value)
  select.value = environment.value?.slug ?? ''
  if (target && target !== environment.value && !busy.value && !saving.value) {
    if (dirty.value && !window.confirm('Discard unsaved changes and switch environments?')) {
      return
    }
    location.assign(`/${target.slug}/`)
  }
}

async function perform(action: () => Promise<void>) {
  busy.value = true
  error.value = ''
  try {
    await action()
  } catch (err) {
    if (err instanceof AccessError && [401, 403].includes(err.status)) {
      location.reload()
    }
    error.value = 'Request failed. Please try again.'
  } finally {
    busy.value = false
  }
}

function changeSize(event: Event) {
  const select = event.target as HTMLSelectElement
  const size = Number(select.value)
  select.value = String(session.value?.pageSize)
  perform(() => savePageSize(size))
}
</script>

<template>
  <div
    v-if="session"
    class="session-controls"
    :class="{ entrance }"
  >
    <select
      v-if="environments.length"
      class="environment"
      aria-label="Environment"
      :title="environment && environmentLabel(environment)"
      :disabled="busy || saving"
      :value="environment?.slug ?? ''"
      @change="switchEnvironment"
    >
      <option
        disabled
        value=""
      >
        Select an environment
      </option>
      <option
        v-for="env in environments"
        :key="env.slug"
        :value="env.slug"
      >
        {{ environmentLabel(env) }}
      </option>
    </select>
    <select
      v-if="environment?.enterpriseWorkspaces"
      class="environment"
      aria-label="Workspace"
      :disabled="busy || saving"
      :value="workspaceId ?? ''"
      @change="switchWorkspace"
    >
      <option value="">
        Workspaces · Global
      </option>
      <option
        v-for="row in workspaces"
        :key="row.id"
        :value="row.id"
      >
        {{ row.name }}
      </option>
    </select>
    <GovernancePanel v-if="environment?.capabilities.includes('king.governance')" />
    <AuditEvents v-if="!entrance || hasCapability('workspaces.list') || hasCapability('ca_certificates.list')" />
    <span
      v-if="rootUnavailable"
      role="status"
    >Gateway root information unavailable</span>
    <strong v-if="environment && readOnly && !entrance">Read only</strong>
    <button
      v-if="narrow && !entrance"
      type="button"
      popovertarget="king-account"
    >
      Account
    </button>
    <div
      id="king-account"
      class="account"
      :popover="narrow && !entrance ? 'auto' : undefined"
    >
      <span
        class="identity"
        :title="session.displayName"
      >{{ session.displayName }}</span>
      <span class="role">{{ session.role }}</span>
      <label v-if="!entrance">
        Rows per page
        <select
          :disabled="busy || saving"
          :value="session.pageSize"
          @change="changeSize"
        >
          <option
            v-for="size in pageSizes"
            :key="size"
            :value="size"
          >
            {{ size }}
          </option>
        </select>
      </label>
      <KButton
        appearance="secondary"
        size="small"
        :disabled="busy || saving"
        @click="perform(logout)"
      >
        Sign out
      </KButton>
    </div>
    <span
      v-if="error"
      class="request-error"
      role="alert"
    >{{ error }}</span>
  </div>
</template>

<style scoped lang="scss">
.session-controls,
.account:not([popover]),
.account:popover-open,
label {
  display: flex;
  align-items: center;
  gap: $kui-space-40;
  margin: 0;
  color: inherit;
  font-size: $kui-font-size-30;
}

.session-controls {
  position: relative;
  white-space: nowrap;
  gap: $kui-space-60;
}

.request-error {
  position: absolute;
  top: calc(100% + 8px);
  right: 0;
  padding: $kui-space-40;
  background: $kui-color-background;
  color: $kui-color-text-danger;
}

.identity {
  max-width: 12vw;
  overflow: hidden;
  text-overflow: ellipsis;
}

select,
button {
  box-sizing: border-box;
  height: 32px;
  padding: 0 $kui-space-40;
  border: 1px solid $kui-color-border;
  border-radius: $kui-border-radius-20;
  background-color: $kui-color-background;
  color: $kui-color-text;
  font: inherit;
  cursor: pointer;

  &:focus-visible {
    outline: 2px solid currentcolor;
    outline-offset: 2px;
  }

  &:disabled {
    opacity: 0.65;
    cursor: default;
  }
}

.environment {
  max-width: min(22vw, 20rem);
  min-width: 0;
  text-overflow: ellipsis;
}

.session-controls:not(.entrance) {
  max-width: calc(100vw - 88px);

  > select, > button, .account:not([popover]) select, .account:not([popover]) button {
    color: inherit;
    border-color: rgb(255 255 255 / 45%);
    background: transparent;

    &:hover {
      background: rgb(255 255 255 / 12%);
    }
  }

  option {
    color: $kui-color-text;
    background: $kui-color-background;
  }
}

.account {
  gap: $kui-space-60;
}

.account[popover] {
  inset: 56px $kui-space-60 auto auto;
  margin: 0;
  padding: $kui-space-60;
  flex-direction: column;
  align-items: stretch;
  border-radius: $kui-border-radius-20;
  border: 1px solid $kui-color-border;
  background: $kui-color-background;
  color: $kui-color-text;
  width: min(18rem, 92vw);

  label {
    justify-content: space-between;
  }
}

.entrance {
  align-items: stretch;
  flex-direction: column;
  white-space: normal;

  .environment {
    height: 40px;
    max-width: 100%;
  }

  .account {
    flex-wrap: wrap;
  }

  button {
    margin-left: auto;
  }
}

.entrance .identity, .account[popover] .identity {
  max-width: 100%;
  overflow-wrap: anywhere;
  white-space: normal;
}

@media (max-width: 960px) {
  .session-controls {
    gap: $kui-space-40;
  }

  .environment {
    max-width: 50vw;
  }
}
</style>
