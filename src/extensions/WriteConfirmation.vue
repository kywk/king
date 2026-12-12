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
        aria-label="變更差異"
        class="changes"
        role="region"
        tabindex="0"
      >
        <table v-if="write.preview.diff.length">
          <thead>
            <tr>
              <th>操作與欄位</th>
              <th>變更前</th>
              <th>變更後</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(change, index) in write.preview.diff"
              :key="index"
            >
              <th scope="row">
                {{ operations[change.op] }}
                <code>{{ change.path || '整筆資源' }}</code>
              </th>
              <td>{{ formatValue(change.before) }}</td>
              <td>{{ formatValue(change.after) }}</td>
            </tr>
          </tbody>
        </table>
        <p v-else>
          預覽沒有欄位差異。
        </p>
      </div>
      <p
        v-if="expired"
        role="alert"
      >
        預覽已失效，請取消並重新預覽。
      </p>
      <template v-else-if="deleting">
        <p
          v-if="!validTarget"
          role="alert"
        >
          預覽缺少有效的資源 ID，無法刪除。
        </p>
        <label v-else>
          請輸入資源 ID <code>{{ write.preview.deleteTarget }}</code> 以確認刪除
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
          >資源 ID 不符，請檢查大小寫及空格。</span>
        </label>
      </template>
    </template>
    <template v-else>
      <p>無法確認變更是否已生效。請勿重送，請先查核目標資源與稽核紀錄。</p>
      <p>請求 ID <code>{{ requestId || '未取得' }}</code></p>
    </template>
    <footer>
      <KButton
        :appearance="write ? 'secondary' : 'primary'"
        autofocus
        @click="dialog?.close()"
      >
        {{ write ? '取消' : '我知道了' }}
      </KButton>
      <KButton
        v-if="write"
        :appearance="deleting ? 'danger' : 'primary'"
        :disabled="!canConfirm"
        @click="confirm"
      >
        {{ deleting ? '確認刪除' : '確認寫入' }}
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
const operations = { add: '新增', remove: '移除', replace: '修改' }
const title = props.write ? '確認正式環境變更' : '寫入結果不明，請勿重送'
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
