<template>
  <PageHeader :title="t('entities.consumer.detail.title', { name: titleName })">
    <HeaderBackButton entity="consumer" />
  </PageHeader>
  <ConsumerConfigCard
    :key="id"
    :config="consumerDetailConfig"
    @fetch:success="onFetchSuccess"
  />
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ConsumerConfigCard } from '@kong-ui-public/entities-consumers'
import { useDetailGeneralConfig } from '@/composables/useDetailGeneralConfig'
import { useI18n } from '@/composables/useI18n'

defineOptions({
  name: 'ConsumerDetail',
})

const route = useRoute()
const { t } = useI18n()
const id = computed(() => route.params.id as string)
const consumer = ref<{ id: string, username: string }>()
const titleName = computed(() => consumer.value?.id === id.value ? consumer.value.username : '')
const config = useDetailGeneralConfig()
const consumerDetailConfig = computed(() => ({
  ...config,
  entityId: id.value,
}))

const onFetchSuccess = (entity: Record<string, unknown>) => {
  if (entity.id === id.value) {
    consumer.value = { id: id.value, username: typeof entity.username === 'string' ? entity.username : id.value }
  }
}
</script>
