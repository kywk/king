<template>
  <p role="alert">
    Unable to verify scope. Choose the parent again from
    <RouterLink :to="{ name: 'service-list' }">
      Services
    </RouterLink>
    <template v-if="$route.meta.entity === 'plugin'">
      or <RouterLink :to="{ name: 'route-list' }">
        Routes
      </RouterLink>
      or <RouterLink :to="{ name: 'consumer-list' }">
        Consumers
      </RouterLink>
    </template>.
  </p>
</template>
