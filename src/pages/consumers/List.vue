<template>
  <PageHeader :title="t('entities.consumer.list.title')">
    <KBadge>Read only</KBadge>
    <template #below-title>
      <SupportText>
        {{ t('entities.consumer.description') }}
        <KExternalLink :href="docsLink">
          {{ t('global.learn.more') }}
        </KExternalLink>
      </SupportText>
    </template>
  </PageHeader>
  <ConsumerList
    :cache-identifier="tableKey('consumers')"
    :config="consumerListConfig"
    :can-create="canWrite"
    :can-delete="canWrite"
    :can-edit="canWrite"
    :can-retrieve="canRetrieve"
    @copy:success="onCopySuccess"
    @copy:error="onCopyError"
  />
</template>

<script setup lang="ts">
import { reactive } from 'vue'
import { ConsumerList } from '@kong-ui-public/entities-consumers'
import type { FilterSchema } from '@kong-ui-public/entities-shared'
import { tableKey, useListGeneralConfig } from '@/composables/useListGeneralConfig'
import { useCopyEventHandlers } from '@/composables/useCopyEventHandlers'
import { canRead } from '@/extensions/session'
import { useI18n } from '@/composables/useI18n'
import { useDocsLink } from '@/composables/useDocsLink'
import { EntityType } from '@/types'

defineOptions({
  name: 'ConsumerList',
})

const { t } = useI18n()
const docsLink = useDocsLink(EntityType.Consumer)

const getViewRoute = (id: string) => {
  return { name: 'consumer-detail', params: { id } }
}

const filterSchema: FilterSchema = {
  username: { type: 'text' },
  custom_id: { type: 'text' },
}

const consumerListConfig = reactive({
  ...useListGeneralConfig(),
  // The official list requires both routes even when write actions are hidden.
  createRoute: { name: 'consumer-list' },
  getViewRoute,
  getEditRoute: getViewRoute,
  filterSchema,
})

const canWrite = async () => false
const canRetrieve = async () => canRead('consumer')

const { onCopySuccess, onCopyError } = useCopyEventHandlers()
</script>
