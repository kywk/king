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
import { ConsumerConfigCard, type EntityRow } from '@kong-ui-public/entities-consumers'
import { useDetailGeneralConfig } from '@/composables/useDetailGeneralConfig'
import { useI18n } from '@/composables/useI18n'

defineOptions({
  name: 'ConsumerDetail',
})

const route = useRoute()
const { t } = useI18n()
const id = computed(() => route.params.id as string)
const consumer = ref<EntityRow>()
const titleName = computed(() => consumer.value?.id === id.value ? consumer.value.username ?? consumer.value.custom_id : '')
const config = useDetailGeneralConfig()
const consumerDetailConfig = computed(() => ({
  ...config,
  entityId: id.value,
}))

const onFetchSuccess = (entity: EntityRow) => {
  consumer.value = entity
}
</script>
