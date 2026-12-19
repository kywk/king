<template>
  <PageHeader
    :title="isEditing ? t('entities.consumer.edit.form.title') : t('entities.consumer.create.form.title')"
  />
  <p
    v-if="error"
    role="alert"
  >
    {{ error }}
  </p>
  <ConsumerForm
    :key="route.fullPath"
    :config="consumerFormConfig"
    :consumer-id="id"
    @error="onError"
    @update="handleUpdate"
  />
</template>

<script setup lang="ts">
import type { AxiosError } from 'axios'
import { computed, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ConsumerForm } from '@kong-ui-public/entities-consumers'
import { useFormGeneralConfig } from '@/composables/useFormGeneralConfig'
import { useFormRedirectOnCancel } from '@/composables/useFormRedirect'
import { useToaster } from '@/composables/useToaster'
import { useI18n } from '@/composables/useI18n'

defineOptions({
  name: 'ConsumerForm',
})

const route = useRoute()
const router = useRouter()
const toaster = useToaster()
const { t } = useI18n()

const error = ref('')
const onError = (err: AxiosError) => {
  const fields = (err.response?.data as { fields?: Record<string, string> })?.fields
  error.value = ['username', 'custom_id'].filter(key => fields?.[key])
    .map(key => key + ' ' + fields?.[key]).join(', ') ||
    (err.response?.status === 403 ? 'Consumer changes are not permitted in this environment.' : '')
}

const id = computed(() => (route.params.id as string) ?? '')
const isEditing = computed(() => !!id.value)

const routeOnCancel = useFormRedirectOnCancel(
  isEditing.value
    ? { name: 'consumer-detail', params: { id: id.value } }
    : { name: 'consumer-list' },
)

const consumerFormConfig = reactive({
  ...useFormGeneralConfig(),
  cancelRoute: routeOnCancel,
})

const handleUpdate = (entity) => {
  router.push({ name: 'consumer-detail', params: { id: entity.id || id.value } })
  toaster.open({
    appearance: 'success',
    message: t(
      isEditing.value ? 'entities.consumer.updated' : 'entities.consumer.created',
      { name: entity.username ?? entity.custom_id },
    ),
  })
}
</script>
