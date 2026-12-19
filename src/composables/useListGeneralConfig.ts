import { reactive, toRefs } from 'vue'
import type { KongManagerBaseTableConfig } from '@kong-ui-public/entities-shared'
import { useBaseGeneralConfig } from './useBaseGeneralConfig'
import { useInfoStore } from '@/stores/info'
import { guiBase } from '@/extensions/workspaces'
import { session } from '@/extensions/session'

const infoStore = useInfoStore()

export const tableKey = (...scope: string[]) =>
  JSON.stringify([guiBase, session.value?.userId, infoStore.kongVersion, ...scope])

export const useListGeneralConfig = () => {
  return reactive({
    ...toRefs(useBaseGeneralConfig()),
    // Kong Gateway OSS only supports exact match and does not support sorting
    isExactMatch: infoStore.kongEdition === 'community',
    disableSorting: infoStore.kongEdition === 'community',
  }) as Pick<KongManagerBaseTableConfig, 'app' | 'workspace' | 'gatewayInfo' | 'isExactMatch' | 'apiBaseUrl' | 'disableSorting'>
}
