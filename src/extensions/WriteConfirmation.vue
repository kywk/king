<template>
  <dialog
    ref="dialog"
    aria-labelledby="write-title"
    :aria-describedby="write ? 'write-target' : undefined"
    @close="emit('finish', dialog?.returnValue === 'confirmed')"
  >
    <h2 id="write-title">
      {{ title }}
    </h2>
    <template v-if="write">
      <p id="write-target">
        <strong>{{ write.environment }}</strong>
        <code>{{ write.method }} {{ write.path }}</code>
      </p>
      <div
        aria-label="Changes"
        class="changes"
        role="region"
        tabindex="0"
      >
        <p v-if="write.preview.secretImpact?.references">
          Referenced by <code>{{ write.preview.secretImpact.references.join(', ') || 'None' }}</code>
        </p>
        <template v-if="write.preview.tlsImpact">
          <p v-if="write.preview.tlsImpact.certificate">
            Target certificate <code>{{ formatValue(write.preview.tlsImpact.certificate) }}</code>
          </p>
          <p v-if="write.preview.tlsImpact.references">
            Referenced by <code>{{ write.preview.tlsImpact.references.join(', ') || 'None' }}</code>
          </p>
        </template>
        <table v-if="write.preview.diff.length">
          <thead>
            <tr>
              <th scope="col">
                Operation and field
              </th>
              <th scope="col">
                Before
              </th>
              <th scope="col">
                After
              </th>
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
      <p
        v-else-if="write.preview.tlsImpact?.blocked || write.preview.secretImpact?.blocked"
        role="alert"
      >
        Remove the listed references before deleting this resource.
      </p>
      <template v-else-if="deleting">
        <p
          v-if="!validTarget"
          role="alert"
        >
          Missing resource ID. Deletion is blocked.
        </p>
        <div v-else>
          <label for="delete-id">
            Type the resource ID <code>{{ write.preview.deleteTarget }}</code> to confirm deletion.
          </label>
          <input
            id="delete-id"
            v-model="typedId"
            :aria-describedby="idMismatch ? 'delete-error' : undefined"
            :aria-invalid="idMismatch"
            autocapitalize="off"
            autocomplete="off"
            :spellcheck="false"
            type="text"
          >
          <span
            v-if="idMismatch"
            id="delete-error"
            role="alert"
          >Enter the exact ID, including case.</span>
        </div>
      </template>
    </template>
    <template v-else>
      <AuditEvents :request-id="requestId" />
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
import AuditEvents from './AuditEvents.vue'
import { KButton } from '@kong/kongponents'
import type { WriteRequest } from './confirmation'

const props = defineProps<{ write?: WriteRequest, requestId?: string }>()
const emit = defineEmits<{ finish: [confirmed: boolean] }>()
const dialog = ref<HTMLDialogElement>()
const typedId = ref('')
const operations = { add: 'Add', remove: 'Remove', replace: 'Replace' }
const title = !props.write ? 'Outcome unknown. Do not retry.'
  : props.write.path.startsWith('/consumer_groups') ? 'Review consumer group changes'
    : props.write.preview.secretImpact ? 'Review key or vault changes'
      : props.write.preview.tlsImpact ? 'Review TLS changes' : 'Review production changes'
const deleting = props.write?.method === 'DELETE'
const target = props.write?.preview.deleteTarget
const validTarget = typeof target === 'string' && /^[!-~]+$/.test(target)
const deadline = Date.parse(props.write?.preview.expiresAt ?? '')
const expired = ref(!(deadline > Date.now()))
const canConfirm = computed(() => !props.write?.preview.secretImpact?.blocked && !props.write?.preview.tlsImpact?.blocked && !expired.value && (!deleting || (validTarget && typedId.value === target)))
const idMismatch = computed(() => typedId.value.length > 0 && typedId.value !== target)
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
  box-sizing: border-box;
  width: min(720px, 94vw);
  max-height: 94dvh;
  margin: auto;
  padding: $kui-space-80;
  border: 0;
  border-radius: $kui-border-radius-40;
  background: $kui-color-background;
  box-shadow: $kui-shadow;
  color: $kui-color-text;
  font-size: $kui-font-size-30;
  line-height: 1.5;
  overflow-wrap: anywhere;
  overscroll-behavior: contain;

  &::backdrop {
    background: rgba(0, 15, 40, 0.5);
  }
}

h2 {
  margin: 0 0 $kui-space-60;
  font-size: $kui-font-size-70;
  line-height: 1.3;
}

p {
  margin: 0;
}

p + p {
  margin-top: $kui-space-40;
}

#write-target {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: $kui-space-40 $kui-space-60;
}

strong, [role="alert"] {
  color: $kui-color-text-danger-strong;
}

.changes {
  max-height: 40dvh;
  margin: $kui-space-60 0;
  overflow: auto;
  border: 1px solid $kui-color-border;
  border-radius: $kui-border-radius-20;

  &:focus-visible {
    outline: 2px solid $kui-color-text-primary-strong;
    outline-offset: 2px;
  }

  p {
    padding: $kui-space-60;
  }
}

table {
  width: 100%;
  table-layout: fixed;
  border-spacing: 0;
  text-align: left;
}

th, td {
  padding: $kui-space-50;
  vertical-align: top;
}

tbody tr + tr > * {
  border-top: 1px solid $kui-color-border;
}

thead th {
  position: sticky;
  top: 0;
  background: $kui-color-background-neutral-weakest;
  border-bottom: 1px solid $kui-color-border;
  color: $kui-color-text-neutral-stronger;
}

th code {
  display: block;
  font-weight: normal;
}

td, code {
  font: 13px/1.5 monospace;
  white-space: pre-wrap;
}

input {
  display: block;
  box-sizing: border-box;
  width: 100%;
  margin-top: $kui-space-40;
  padding: $kui-space-40 $kui-space-50;
  font: inherit;
  color: inherit;
  border: 1px solid $kui-color-border;
  border-radius: $kui-border-radius-20;

  &:focus {
    outline: 2px solid transparent;
    border-color: $kui-color-text-primary-strong;
    box-shadow: $kui-shadow-focus;
  }

  &[aria-invalid="true"] {
    border-color: $kui-color-text-danger;
  }
}

footer {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: $kui-space-50;
  margin-top: $kui-space-80;
}

@media (max-width: 540px) {
  dialog {
    padding: $kui-space-60;
  }

  table {
    min-width: 480px;
  }

  tbody th, thead th:first-child {
    position: sticky;
    left: 0;
    width: 120px;
    border-right: 1px solid $kui-color-border;
  }

  tbody th {
    background: $kui-color-background;
  }

  thead th {
    z-index: 1;

    &:first-child {
      z-index: 2;
    }
  }
}
</style>
