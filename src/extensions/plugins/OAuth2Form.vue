<template>
  <form @submit.prevent="save">
    <p>OAuth2 · Client credentials · {{ scope }}</p>
    <KAlert
      v-if="error"
      appearance="danger"
    >
      {{ error }}
    </KAlert>
    <KInput
      v-model="key"
      type="password"
      label="Provision key (synthetic input only)"
      autocomplete="new-password"
      :required="!pluginId"
      :show-password-mask-toggle="false"
    />
    <p v-if="pluginId">
      Leave blank to keep the current key.
    </p>
    <KInput
      v-model="expiration"
      type="number"
      label="Token expiration (seconds)"
      required
    />
    <KButton
      type="submit"
      :disabled="!ready || saving"
    >
      Save
    </KButton>
    <KButton
      appearance="secondary"
      :to="config.cancelRoute"
    >
      Cancel
    </KButton>
  </form>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { apiService } from '@/services/apiService'
import { saving } from '@/extensions/session'

const props = defineProps<{
  pluginId?: string
  config: { entityType?: string, entityId?: string, cancelRoute: RouteLocationRaw }
}>()
const emit = defineEmits(['update'])
const key = ref('')
const expiration = ref('7200')
const error = ref('')
const parent = props.config.entityType
const prefix = parent ? parent + '/' + props.config.entityId + '/' : ''
const scope = ref(props.pluginId ? '' : prefix || 'Global')
const ready = ref(false)

onMounted(async () => {
  if (parent === 'consumers') return
  if (props.pluginId) {
    try {
      const { data } = await apiService.findRecord<{ name: string, route?: { id: string }, service?: { id: string }, config: { token_expiration: number, enable_client_credentials: boolean } }>('plugins', props.pluginId)
      if (data.name !== 'oauth2' || !data.config.enable_client_credentials) throw new Error()
      expiration.value = String(data.config.token_expiration)
      scope.value = data.route ? 'Route ' + data.route.id : data.service ? 'Service ' + data.service.id : 'Global'
    } catch {
      error.value = 'Cannot edit this plugin as an OAuth2 client credentials policy.'
      return
    }
  }
  ready.value = true
})

async function save() {
  if (!ready.value) return
  const config = {
    token_expiration: Number(expiration.value),
    ...(key.value ? { provision_key: key.value } : {}),
  }
  try {
    const response = props.pluginId
      ? await apiService.updateRecord('plugins', props.pluginId, { config })
      : await apiService.createRecord(prefix + 'plugins', {
        name: 'oauth2',
        config: { ...config, enable_client_credentials: true, hide_credentials: true },
        ...(parent ? { [parent.slice(0, -1)]: { id: props.config.entityId } } : {}),
      })
    emit('update', response.data)
  } catch {
    error.value = 'Change was not confirmed. Check values and permissions.'
  } finally {
    key.value = ''
  }
}
</script>
