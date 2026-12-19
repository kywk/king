<script setup lang="ts">
import { ref } from 'vue'
import { KButton } from '@kong/kongponents'
import { AccessError, environment, hasCapability, request, session, slug } from './session'
import { apiBase, workspaceId } from './workspaces'

interface Entry {
  requestId: string
  action: string
  resourceId: string
  occurredAt: string
  revision: number
  result: string | null
  resultAt: string | null
  reconciled: string | null
  reconciledAt: string | null
  reason: string | null
  evidenceRef: string | null
  unresolved: boolean
}

const props = defineProps<{ requestId?: string }>()
const dialog = ref<HTMLDialogElement>()
const id = ref('')
const start = ref('')
const end = ref('')
const rows = ref<Entry[]>([])
const next = ref('')
const selected = ref('')
const outcome = ref('')
const reason = ref('')
const evidence = ref('')
const error = ref('')
const busy = ref(false)
const base = apiBase + '/audit-events'
function canReconcile(action: string) {
  const kind = action.split('.')[0]
  const caps = environment.value?.capabilities
  return caps?.includes('audit.reconcile') && (caps.includes(kind + '.write') ||
    ['create', 'update', 'delete'].some(op => hasCapability(kind + '.' + op)))
}

const localTime = (value: string) => new Date(value).toLocaleString()

function select(target = '') {
  selected.value = target
  outcome.value = reason.value = evidence.value = ''
}

async function search(cursor = '', resolve = false) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  rows.value = []
  next.value = ''
  try {
    if (resolve) {
      await request(base + '/' + selected.value + '/reconciliation', 'POST', JSON.stringify({
        outcome: outcome.value, reason: reason.value, evidenceRef: evidence.value,
      }))
      id.value = selected.value
    }
    const params = new URLSearchParams()
    if (id.value) params.set('requestId', id.value)
    if (start.value) params.set('start', new Date(start.value).toISOString())
    if (end.value) params.set('end', new Date(end.value).toISOString())
    if (cursor) params.set('cursor', cursor)
    const page = await (await request(base + '?' + params)).json()
    rows.value = page.data
    next.value = page.next
  } catch (err) {
    if (err instanceof AccessError && [401, 403].includes(err.status)) {
      location.reload()
    }
    error.value = err instanceof AccessError && err.status === 409
      ? 'This request cannot be reconciled. Search again to check its status.'
      : 'Could not verify the audit trail. Check the filters and search again.'
  } finally {
    select()
    busy.value = false
  }
}

function open() {
  id.value = props.requestId || ''
  start.value = end.value = ''
  dialog.value?.showModal()
  search()
}
</script>

<template>
  <KButton
    v-if="environment?.capabilities.includes('audit.read')"
    size="small"
    :disabled="busy"
    @click="open"
  >
    Audit events
  </KButton>
  <Teleport to="body">
    <dialog
      ref="dialog"
      aria-label="Audit events"
      @close="select()"
    >
      <header>
        <h2>My audit events · {{ slug }} · {{ session?.displayName }}</h2>
        <p v-if="environment?.enterpriseWorkspaces">
          Workspace · {{ workspaceId || 'Global' }}
        </p>
        <KButton
          appearance="secondary"
          size="small"
          @click="dialog?.close()"
        >
          Close
        </KButton>
      </header>
      <form @submit.prevent="search()">
        <fieldset :disabled="busy">
          <label>
            Request ID<input
              v-model.trim="id"
              maxlength="128"
              pattern="[A-Za-z0-9_\-]+"
            >
          </label>
          <label>
            From (local)<input
              v-model="start"
              type="datetime-local"
            >
          </label>
          <label>
            Until (exclusive)<input
              v-model="end"
              type="datetime-local"
            >
          </label>
          <KButton type="submit">
            Search
          </KButton>
        </fieldset>
      </form>
      <p
        v-if="error"
        role="alert"
      >
        {{ error }}
      </p>
      <p
        v-else-if="!rows.length"
        role="status"
      >
        {{ busy ? 'Loading…' : 'No matching requests.' }}
      </p>
      <article
        v-for="entry in rows"
        :key="entry.requestId"
      >
        <strong>{{ entry.action }} · {{ entry.resourceId }}</strong>
        <div>Request ID <code>{{ entry.requestId }}</code> · Revision {{ entry.revision }}</div>
        <div>Intent · {{ localTime(entry.occurredAt) }}</div>
        <div>Result · {{ entry.result || (entry.unresolved ? 'missing' : 'pending') }} {{ entry.resultAt && localTime(entry.resultAt) }}</div>
        <div v-if="entry.reconciled">
          Reconciled · {{ entry.reconciled }} · {{ entry.reason }} · {{ entry.evidenceRef }} · {{ entry.reconciledAt && localTime(entry.reconciledAt) }}
        </div>
        <template v-if="entry.unresolved && canReconcile(entry.action)">
          <KButton
            v-if="selected !== entry.requestId"
            size="small"
            appearance="secondary"
            @click="select(entry.requestId)"
          >
            Reconcile
          </KButton>
          <form
            v-else
            @submit.prevent="search('', true)"
          >
            <p>Verify the current state in Kong first. This adds a permanent audit record without resending the write.</p>
            <fieldset>
              <label>
                Outcome<select
                  v-model="outcome"
                  required
                >
                  <option value="">Choose outcome</option>
                  <option value="succeeded">Succeeded</option>
                  <option value="failed">Failed</option>
                </select>
              </label>
              <label>
                Reason<select
                  v-model="reason"
                  required
                >
                  <option value="">Choose reason</option>
                  <option value="gateway-verified">Verified in Kong</option>
                  <option value="change-record-verified">Verified change record</option>
                </select>
              </label>
              <label>
                Evidence ticket<input
                  v-model.trim="evidence"
                  required
                  placeholder="OPS-123"
                  pattern="[A-Z][A-Z0-9]{1,15}-[0-9]{1,16}"
                >
              </label>
              <KButton type="submit">
                Confirm reconciliation
              </KButton>
              <KButton
                type="button"
                appearance="secondary"
                @click="select()"
              >
                Cancel
              </KButton>
            </fieldset>
          </form>
        </template>
      </article>
      <KButton
        v-if="next"
        @click="search(next)"
      >
        Next page
      </KButton>
    </dialog>
  </Teleport>
</template>

<style scoped lang="scss">
dialog {
  width: min(860px, 94vw);
  max-height: 85vh;
  margin: auto;
  padding: 24px;
  overflow: auto;
  overflow-wrap: anywhere;
  border: 0;
  border-radius: $kui-border-radius-30;
  color: $kui-color-text;
  background: $kui-color-background;

  &::backdrop {
    background: rgb(0 0 0 / 45%);
  }
}

header, fieldset {
  display: flex;
  align-items: end;
  flex-wrap: wrap;
  gap: 12px;
  border: 0;
  padding: 0;
  margin: 0 0 16px;
  min-width: 0;
}

header {
  justify-content: space-between;
  align-items: center;
}

article {
  border-top: 1px solid $kui-color-border;
  padding: 16px 0;
  line-height: 1.7;
}

label {
  display: grid;
  gap: 4px;
  max-width: 100%;
}

input, select {
  min-width: 0;
  height: 40px;
  padding: 0 8px;
  border: 1px solid $kui-color-border;
  border-radius: $kui-border-radius-20;
}

[role="alert"] {
  color: $kui-color-text-danger;
}
</style>
