<script setup lang="ts">
import { KButton, KCard } from '@kong/kongponents'
import { parseQuery } from 'vue-router'
import { parentScope } from './parentScope'
import SessionControls from './SessionControls.vue'
import { guiBase } from './workspaces'
import { slug } from './session'

defineProps<{ status: number }>()

const path = /^[a-z][a-z0-9-]{0,62}$/.test(slug) ? location.pathname : '/'
const page = path.slice(guiBase.length)
const pluginForm = /^plugins\/(select|[^/]+\/(create|[^/]+\/edit))$/i.test(page)
const routeForm = /^routes\/(create|[^/]+\/edit)$/i.test(page)
const parent = pluginForm || routeForm ? parentScope(parseQuery(location.search), routeForm ? 'routes' : 'plugins') : null
const returnTo = parent ? `${path}?${parent.key}=${parent.id}` : path
const loginUrl = `/auth/login?returnTo=${encodeURIComponent(returnTo)}`
</script>

<template>
  <header>
    <img
      src="@/assets/logo.svg?external"
      alt="Kong Manager OSS"
    >
  </header>
  <main>
    <KCard :title="status === 401 ? 'Sign in to King' : status ? 'Unable to open King' : 'Environments'">
      <template v-if="status === 401">
        <p
          v-if="parent === false"
          role="alert"
        >
          Invalid scope. <a :href="`/${slug}/`">Choose the parent again</a>
        </p>
        <KButton
          v-else
          :to="loginUrl"
        >
          Sign in with SSO
        </KButton>
      </template>
      <template v-else>
        <p
          v-if="status"
          role="alert"
        >
          {{ status === 403 ? 'You do not have access to this environment.' : 'Check your connection and try again.' }}
          <a
            v-if="slug"
            href="/"
          >Return to environment selection</a>
          <a
            v-else
            href="/"
          >Retry</a>
        </p>
        <SessionControls entrance />
      </template>
    </KCard>
  </main>
</template>

<style scoped lang="scss">
:global(body) {
  margin: 0;
}

header {
  display: flex;
  align-items: center;
  height: 60px;
  padding-inline: $kui-space-80;
  background: var(--kong-ui-app-navbar-background, $kui-color-background-inverse);
}

main {
  max-width: 488px;
  margin: 12vh auto;
  padding: $kui-space-80;
}
</style>
