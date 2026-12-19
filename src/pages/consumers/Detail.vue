<template>
  <PageHeader :title="t('entities.consumer.detail.title', { name: titleName })">
    <KBadge v-if="!mayWrite('consumer')">
      Read only
    </KBadge>
    <HeaderBackButton entity="consumer" />
    <HeaderEditButton
      v-if="canOpen('consumer-edit')"
      entity="consumer"
    />
  </PageHeader>
  <KTabs
    :model-value="initialHash"
    :tabs="tabs"
    @change="onTabChange"
  >
    <template #configuration>
      <ConsumerConfigCard
        :key="id"
        :config="consumerDetailConfig"
        @fetch:success="onFetchSuccess"
      />
      <ConsumerAuthPanel
        v-if="consumer?.id === id"
        :key="'credentials-' + id"
        :consumer="id"
      />
    </template>
    <template #plugins>
      <router-view />
    </template>
  </KTabs>
</template>

<script setup lang="ts">
import ConsumerAuthPanel from '@/extensions/ConsumerAuthPanel.vue'
import { computed, ref, watch } from 'vue'
import { canOpen, mayWrite } from '@/extensions/session'
import { useTabs } from '@/composables/useTabs'
import { apiService } from '@/services/apiService'
import { useRoute } from 'vue-router'
import { ConsumerConfigCard } from '@kong-ui-public/entities-consumers'
import { useDetailGeneralConfig } from '@/composables/useDetailGeneralConfig'
import { useI18n } from '@/composables/useI18n'

defineOptions({
  name: 'ConsumerDetail',
})

const route = useRoute()
const { kongponentTabs: tabs, initialHash, onTabChange } = useTabs([
  { title: 'Configuration', route: { name: 'consumer-detail' } },
  { title: 'Plugins', route: { name: 'consumer-detail-plugins' } },
].filter(tab => canOpen(tab.route.name)))
const { t } = useI18n()
const id = computed(() => route.params.id as string)
const consumer = ref<{ id: string, username: string }>()
const titleName = computed(() => consumer.value?.id === id.value ? consumer.value.username : id.value)
const config = useDetailGeneralConfig()
const consumerDetailConfig = computed(() => ({
  ...config,
  entityId: id.value,
}))

const onFetchSuccess = (entity: Record<string, unknown>) => {
  if (entity.id === id.value) {
    consumer.value = { id: id.value, username: String(entity.username || entity.custom_id || id.value) }
  }
}

watch(id, async (value) => {
  if (route.name === 'consumer-detail-plugins') {
    try {
      const { data } = await apiService.findRecord<{ id: string, username: string }>('consumers', value)
      onFetchSuccess(data)
    } catch {
      // Keep the ID as the heading when the display name is unavailable.
    }
  }
}, { immediate: true })
</script>
