<template>
  <dialog
    ref="dialog"
    :aria-label="title"
    @close="emit('finish', dialog?.returnValue === 'confirmed')"
  >
    <h2>{{ title }}</h2>
    <template v-if="write">
      <p>
        <strong>{{ write.environment }}</strong>
        <code>{{ write.method }} {{ write.path }}</code>
      </p>
      <div
        aria-label="Changes"
        class="changes"
        role="region"
        tabindex="0"
      >
        <table v-if="write.preview.diff.length">
          <thead>
            <tr>
              <th>Operation and field</th>
              <th>Before</th>
              <th>After</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(change, index) in write.preview.diff"
              :key="index"
            >
              <th scope="row">
                {{ operations[change.op] }}
                <code>{{ change.path || 'Resource' }}</code>
              </th>
              <td>{{ formatValue(change.before) }}</td>
              <td>{{ formatValue(change.after) }}</td>
            </tr>
          </tbody>
        </table>
        <p v-else>
          No fields changed.
        </p>
      </div>
      <p
        v-if="expired"
        role="alert"
      >
        Preview expired. Cancel and review again.
      </p>
      <template v-else-if="deleting">
        <p
          v-if="!validTarget"
          role="alert"
        >
          Missing resource ID. Deletion is blocked.
        </p>
        <label v-else>
          Type the resource ID <code>{{ write.preview.deleteTarget }}</code> to confirm deletion.
          <input
            v-model="typedId"
            autocapitalize="off"
            autocomplete="off"
            :spellcheck="false"
            type="text"
          >
          <span
            v-if="typedId && !canConfirm"
            role="alert"
          >Enter the exact ID, including case.</span>
        </label>
      </template>
    </template>
    <template v-else>
      <p>Check the resource and audit trail before making another change.</p>
      <p>Request ID <code>{{ requestId || 'unavailable' }}</code></p>
    </template>
    <footer>
      <KButton
        :appearance="write ? 'secondary' : 'primary'"
        autofocus
        @click="dialog?.close()"
      >
        {{ write ? 'Cancel' : 'Close' }}
      </KButton>
      <KButton
        v-if="write"
        :appearance="deleting ? 'danger' : 'primary'"
        :disabled="!canConfirm"
        @click="confirm"
      >
        {{ deleting ? 'Delete' : 'Confirm changes' }}
      </KButton>
    </footer>
  </dialog>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { KButton } from '@kong/kongponents'
import type { WriteRequest } from './confirmation'

const props = defineProps<{ write?: WriteRequest, requestId?: string }>()
const emit = defineEmits<{ finish: [confirmed: boolean] }>()
const dialog = ref<HTMLDialogElement>()
const typedId = ref('')
const operations = { add: 'Add', remove: 'Remove', replace: 'Replace' }
const title = props.write ? 'Review production changes' : 'Outcome unknown. Do not retry.'
const deleting = props.write?.method === 'DELETE'
const target = props.write?.preview.deleteTarget
const validTarget = typeof target === 'string' && /^[!-~]+$/.test(target)
const deadline = Date.parse(props.write?.preview.expiresAt ?? '')
const expired = ref(!(deadline > Date.now()))
const canConfirm = computed(() => !expired.value && (!deleting || (validTarget && typedId.value === target)))
let timer: number | undefined

function formatValue(value: unknown) {
  return value === undefined ? '—' : JSON.stringify(value, null, 2)
}

function confirm() {
  if (Date.now() >= deadline) {
    expired.value = true
  }
  if (canConfirm.value) {
    dialog.value?.close('confirmed')
  }
}

onMounted(() => {
  dialog.value?.showModal()
  if (!expired.value) {
    timer = window.setTimeout(() => {
      expired.value = true
    }, deadline - Date.now())
  }
})

onUnmounted(() => window.clearTimeout(timer))
</script>

<style lang="scss" scoped>
dialog {
  width: min(640px, 94vw);
  padding: 24px;
  border: 0;
  border-radius: $kui-border-radius-40;
  box-shadow: $kui-shadow;
  color: $kui-color-text;
  font-size: 14px;
  overflow-wrap: anywhere;

  &::backdrop {
    background: rgba(0, 15, 40, 0.5);
  }
}

h2 {
  font-size: 20px;
  margin-bottom: 16px;
}

strong, [role="alert"] {
  color: $kui-color-text-danger-strong;
}

.changes {
  max-height: 40vh;
  overflow: auto;
  margin-bottom: 16px;
}

table {
  width: 100%;
  table-layout: fixed;
  border-collapse: collapse;
  text-align: left;
}

th, td {
  padding: 8px;
  vertical-align: top;
  border-bottom: 1px solid $kui-color-border;
}

thead {
  background: $kui-color-background-neutral-weakest;
}

td, code {
  font: 13px/1.5 monospace;
  white-space: pre-wrap;
}

input {
  display: block;
  width: 100%;
  margin-top: 8px;
  padding: 8px;
  border: 1px solid $kui-color-border;
  border-radius: $kui-border-radius-20;

  &:focus {
    outline: none;
    box-shadow: $kui-shadow-focus;
  }
}

footer {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
  margin-top: 24px;
}
</style>
