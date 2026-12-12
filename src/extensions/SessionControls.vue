<script setup lang="ts">
import { ref } from 'vue'
import { AccessError, dirty, readOnly, saving, environment, environmentLabel, environments, logout, pageSizes, savePageSize, session } from './session'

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
  >
    <select
      v-if="environments.length"
      aria-label="Environment"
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
    <strong v-if="environment && readOnly">Read only</strong>
    <span class="identity">{{ session.displayName }}</span>
    <span>{{ session.role }}</span>
    <label>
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
    <button
      :disabled="busy || saving"
      type="button"
      @click="perform(logout)"
    >
      Sign out
    </button>
    <span
      v-if="error"
      class="request-error"
      role="alert"
    >{{ error }}</span>
  </div>
</template>

<style scoped lang="scss">
.session-controls,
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
}

button {
  color: $kui-color-text-primary-strong;
}
</style>
