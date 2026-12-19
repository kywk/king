<template>
  <section
    v-if="hasCapability('health.list')"
    class="health"
  >
    <KButton
      appearance="secondary"
      :disabled="loading"
      @click="refresh"
    >
      Refresh health
    </KButton>
    <span
      v-if="failed"
      role="alert"
    >Health unavailable</span>
    <span
      v-for="row in rows"
      :key="row.id"
    >
      {{ row.target }}
      <KBadge :appearance="row.health === 'HEALTHY' ? 'success' : row.health === 'UNHEALTHY' ? 'danger' : 'neutral'">
        {{ row.health || 'Unknown' }}
      </KBadge>
    </span>
  </section>
  <TargetsList
    :key="revision"
    :cache-identifier="cacheIdentifier"
    :config="targetListConfig"
    :can-create="canCreate"
    :can-delete="canDelete"
    :can-edit="canEdit"
    :can-retrieve="canRetrieve"
    @copy:success="onCopySuccess"
    @copy:error="onCopyError"
    @create:target="onCreateSuccess"
    @update:target="onUpdateSuccess"
    @delete:success="onDeleteSuccess"
    @health-actions:healthy="mark($event, 'healthy')"
    @health-actions:unhealthy="mark($event, 'unhealthy')"
  />
</template>

<script setup lang="ts">
import { useCopyEventHandlers } from '@/composables/useCopyEventHandlers'
import { useI18n } from '@/composables/useI18n'
import { tableKey, useListGeneralConfig } from '@/composables/useListGeneralConfig'
import { useToaster } from '@/composables/useToaster'
import { hasCapability } from '@/extensions/session'
import { useTargetHealth } from '@/extensions/useTargetHealth'
import { TargetsList, type EntityRow } from '@kong-ui-public/entities-upstreams-targets'
import { computed, reactive } from 'vue'
import { useRoute } from 'vue-router'

defineOptions({
  name: 'TargetList',
})

const route = useRoute()
const toaster = useToaster()
const { t } = useI18n()
const upstreamId = computed(() => route.params.id as string)
const cacheIdentifier = computed(() => tableKey('targets', upstreamId.value))
const { rows, revision, loading, failed, refresh, canMark, mark } = useTargetHealth(upstreamId)

const canCreate = async () => hasCapability('targets.create')
const canDelete = async () => hasCapability('targets.delete')
const canEdit = async () => hasCapability('targets.update')
const canRetrieve = async () => hasCapability('targets.get')

const targetListConfig = reactive({
  ...useListGeneralConfig(),
  upstreamId,
  disableSorting: true, // TODO: Admin API does not support sorting targets yet
  canMarkHealthy: (row: EntityRow) => canMark(row, 'healthy'),
  canMarkUnhealthy: (row: EntityRow) => canMark(row, 'unhealthy'),
})

const { onCopySuccess, onCopyError } = useCopyEventHandlers()

const onCreateSuccess = (entity: EntityRow) => {
  refresh()
  toaster.open({
    appearance: 'success',
    message: t('entities.target.created', {
      name: entity.target ?? entity.id,
    }),
  })
}

const onUpdateSuccess = (entity: EntityRow) => {
  refresh()
  toaster.open({
    appearance: 'success',
    message: t('entities.target.updated', {
      name: entity.target ?? entity.id,
    }),
  })
}

const onDeleteSuccess = (entity: EntityRow) => {
  refresh()
  toaster.open({
    appearance: 'success',
    message: t('entities.target.deleted', {
      name: entity.target ?? entity.id,
    }),
  })
}
</script>

<style scoped lang="scss">
.health {
  align-items: center;
  display: flex;
  flex-wrap: wrap;
  gap: $kui-space-50;
  margin-bottom: $kui-space-60;
}
</style>
