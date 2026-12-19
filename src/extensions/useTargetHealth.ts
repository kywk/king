import { ref, watch, type Ref } from 'vue'
import type { EntityRow } from '@kong-ui-public/entities-upstreams-targets'
import { useToaster } from '@/composables/useToaster'
import { apiService } from '@/services/apiService'
import { hasCapability } from './session'

type Action = 'healthy' | 'unhealthy'

export function useTargetHealth(id: Ref<string>) {
  const rows = ref<EntityRow[]>([])
  const revision = ref(0)
  const loading = ref(false)
  const failed = ref(false)
  const toaster = useToaster()
  let sequence = 0

  async function refresh() {
    const token = ++sequence
    rows.value = []
    if (!hasCapability('health.list')) {
      loading.value = false
      return
    }
    loading.value = true
    failed.value = false
    try {
      const result = await apiService.findAll<{ data: EntityRow[] }>(`upstreams/${id.value}/health`, { size: 1000 })
      if (token === sequence) rows.value = result.data.data
    } catch {
      if (token === sequence) failed.value = true
    } finally {
      if (token === sequence) {
        loading.value = false
        // The official table evaluates each action's permission on mount.
        revision.value++
      }
    }
  }

  watch(id, refresh, { immediate: true })

  const canMark = async (row: EntityRow, action: Action) =>
    hasCapability('targets.' + action) && rows.value.some(item =>
      item.id === row.id && item.health === (action === 'healthy' ? 'UNHEALTHY' : 'HEALTHY'))

  async function mark(row: EntityRow, action: Action) {
    if (!await canMark(row, action)) return
    try {
      await apiService.put(`upstreams/${id.value}/targets/${row.id}/${action}`)
      await refresh()
      const confirmed = rows.value.some(item => item.id === row.id && item.health === action.toUpperCase())
      toaster.open({
        appearance: confirmed ? 'success' : 'warning',
        message: confirmed ? `${row.target} · ${action}` : 'Health change pending. Refresh to verify.',
      })
    } catch (error) {
      if ((error as Error).name !== 'CanceledError') {
        toaster.open({ appearance: 'danger', message: 'Unable to change target health.' })
      }
      await refresh()
    }
  }

  return { rows, revision, loading, failed, refresh, canMark, mark }
}
