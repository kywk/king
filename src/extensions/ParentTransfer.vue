<template>
  <details @toggle="load">
    <summary>{{ plugin ? 'Change plugin scope' : 'Move route to another service' }}</summary>
    <p v-if="plugin">
      Consumer, consumer group and combined scopes cannot be moved.
    </p>
    <p
      v-if="error"
      role="alert"
    >
      {{ error }}
    </p>
    <form
      v-if="current && !error"
      @submit.prevent="transfer"
    >
      <label>
        New scope
        <select
          v-model="destination"
          required
          @change="parentId = ''"
        >
          <option
            disabled
            value=""
          >
            Choose a scope
          </option>
          <option
            v-for="scope in choices"
            :key="scope"
            :value="scope"
          >
            {{ scope }}
          </option>
        </select>
      </label>
      <label v-if="destination && destination !== 'global'">
        New {{ destination }} ID
        <input
          v-model.trim="parentId"
          required
          type="text"
        >
      </label>
      <p aria-live="polite">
        {{ current === 'global' && !plugin ? 'No service' : current }} → {{ next || 'Choose a target' }}
      </p>
      <p v-if="next">
        {{ impact }}
      </p>
      <KButton
        :disabled="!next || next === current || saving"
        type="submit"
      >
        Confirm change
      </KButton>
    </form>
  </details>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { apiService } from '@/services/apiService'
import { mayWritePlugin, saving } from './session'
import { parentScope } from './parentScope'

const props = defineProps<{ id: string, plugin?: string }>()
const route = useRoute()
const router = useRouter()
const kind = props.plugin ? 'plugins' : 'routes'
const current = ref('')
const destination = ref('')
const parentId = ref('')
const error = ref('')
const choices = computed(() => props.plugin
  ? ['service', 'route', 'global'].filter(scope => mayWritePlugin(props.plugin!, 'update', scope))
  : ['service'])
const next = computed(() => {
  if (destination.value === 'global') return 'global'
  const parent = parentScope({ [destination.value + 'Id']: parentId.value }, kind)
  return parent ? destination.value + ':' + parent.id : ''
})
const impact = computed(() => {
  if (!props.plugin) return 'Matching requests will be forwarded to the new service.'
  if (next.value === 'global') return 'The plugin will apply across the gateway, subject to more specific configurations.'
  return 'The plugin will apply only to the selected ' + destination.value + '.'
})

interface Entity {
  id: string
  name: string
  service?: { id: string }
  route?: { id: string }
  consumer?: unknown
  consumer_group?: unknown
}

async function load(event: Event) {
  if (!(event.target as HTMLDetailsElement).open) return
  current.value = destination.value = parentId.value = error.value = ''
  try {
    const { data } = await apiService.findRecord<Entity>(kind, props.id)
    const scope = data.service ? 'service' : data.route ? 'route' : 'global'
    const parent = data.service || data.route
    const entry = parentScope(route.query, kind)
    if (data.id !== props.id || data.consumer || data.consumer_group || (data.service && data.route) ||
      entry === false || (entry && (entry.id !== parent?.id || entry.key !== scope + 'Id')) ||
      (props.plugin && (data.name !== props.plugin || !choices.value.includes(scope)))) {
      throw new Error()
    }
    current.value = parent ? scope + ':' + parent.id : 'global'
  } catch {
    error.value = 'Cannot verify the current scope or permission. Reload the detail page.'
  }
}

async function transfer() {
  const scope = destination.value
  if (!next.value || current.value === next.value || !choices.value.includes(scope) || saving.value) return
  const id = parentId.value
  const query = scope === 'global' ? {} : { [scope + 'Id']: id }
  try {
    await apiService.patch(kind + '/' + props.id, {
      king_from_scope: current.value,
      service: scope === 'service' ? { id } : null,
      ...(props.plugin && { route: scope === 'route' ? { id } : null }),
    })
    location.replace(router.resolve({ name: route.name!, params: route.params, query }).href)
  } catch {
    error.value = 'Change not confirmed. Reload to check the current scope before retrying.'
  }
}
</script>

<style scoped>
details {
  margin-bottom: 16px;
}

summary {
  cursor: pointer;
}

label, p {
  display: block;
  margin-block: 12px;
}

select, input {
  box-sizing: border-box;
  min-height: 36px;
  padding-inline: 8px;
}

input {
  width: min(100%, 360px);
}
</style>
