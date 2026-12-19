import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { parentScope } from '@/extensions/parentScope'
import { apiService } from '@/services/apiService'

export function useParentScope(kind: 'routes' | 'plugins') {
  const route = useRoute()
  const scope = computed(() => parentScope(route.query, kind))
  const status = ref<'checking' | 'ready' | 'invalid'>('checking')

  watch(scope, async (parent, _, onCleanup) => {
    if (!parent) {
      status.value = parent === null ? 'ready' : 'invalid'
      return
    }
    status.value = 'checking'
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    try {
      const { data } = await apiService.get<{ id: string }>(`${parent.typeLiteral}/${parent.id}`, { signal: controller.signal })
      if (!controller.signal.aborted) status.value = data.id === parent.id ? 'ready' : 'invalid'
    } catch {
      if (!controller.signal.aborted) status.value = 'invalid'
    }
  }, { immediate: true })

  return { status, entityScope: computed(() => scope.value || null) }
}
