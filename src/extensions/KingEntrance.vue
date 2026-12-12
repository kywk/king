<script setup lang="ts">
import { KButton, KCard } from '@kong/kongponents'
import SessionControls from './SessionControls.vue'
import { slug } from './session'

defineProps<{ status: number }>()

const returnTo = /^[a-z][a-z0-9-]{0,62}$/.test(slug) ? location.pathname : '/'
const loginUrl = `/auth/login?returnTo=${encodeURIComponent(returnTo)}`
</script>

<template>
  <main>
    <KCard title="King · Kong Manager">
      <template v-if="status === 401">
        <KButton :to="loginUrl">
          Sign in with SSO
        </KButton>
      </template>
      <template v-else>
        <p v-if="!status">
          Choose an environment to open Kong Manager.
        </p>
        <p
          v-else
          role="alert"
        >
          {{ status === 403 ? 'You do not have access to this environment.' : 'Unable to load King. Please try again.' }}
          <a href="/">Return to environment selection</a>
        </p>
        <SessionControls />
      </template>
    </KCard>
  </main>
</template>

<style scoped lang="scss">
main {
  max-width: 960px;
  margin: 12vh auto;
  padding: $kui-space-80;
}
</style>
