<template>
  <AppLayout
    :sidebar-top-items="sidebarItems"
  >
    <template #navbar-right>
      <IAMNative v-if="hasCapability('iam-native.read')" />
      <SessionControls />
    </template>
    <template #sidebar-header>
      <NavbarLogo />
    </template>
    <router-view />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { AppLayout, type SidebarPrimaryItem } from '@kong-ui-public/app-layout'
import IAMNative from './extensions/IAMNative.vue'
import SessionControls from './extensions/SessionControls.vue'
import { registry } from './extensions/activeRegistry'
import { canOpen, hasCapability } from './extensions/session'
import NavbarLogo from '@/components/NavbarLogo.vue'

const route = useRoute()

const sidebarItems = computed<Array<SidebarPrimaryItem>>(() => [
  {
    name: 'Overview',
    to: { name: 'overview' },
    key: 'Overview',
    active: route.name === 'overview',
  },
  {
    name: 'Gateway Services',
    to: { name: 'service-list' },
    key: 'Gateway Services',
    active: route.meta?.entity === 'service',
  },
  {
    name: 'Routes',
    to: { name: 'route-list' },
    key: 'Routes',
    active: route.meta?.entity === 'route',
  },
  {
    name: 'Consumers',
    to: { name: 'consumer-list' },
    key: 'Consumers',
    active: route.meta?.entity === 'consumer',
  },
  {
    name: 'Plugins',
    to: { name: 'plugin-list' },
    key: 'Plugins',
    active: route.meta?.entity === 'plugin',
  },
  { name: 'Consumer Groups', key: 'ConsumerGroups', to: { name: 'consumer-groups' }, active: route.name === 'consumer-groups' },
  { name: 'Keys & Vaults', key: 'Secrets', to: { name: 'secrets' }, active: route.name === 'secrets' || route.meta.list === 'secrets' },
  { name: 'TLS', key: 'TLS', to: { name: 'tls' }, active: route.name === 'tls' || route.meta.list === 'tls' },
  {
    name: 'Upstreams',
    to: { name: 'upstream-list' },
    key: 'Upstreams',
    active: route.meta?.entity === 'upstream',
  },
  ...registry.resources.map(({ key, name, title }) => ({
    key,
    name: title,
    to: { name },
    active: route.name === name,
  })),
].filter(item => canOpen(item.to.name) || registry.canOpen(item.to.name, hasCapability)))
</script>

<style scoped lang="scss">
:deep(.navbar-content-right) {
  flex: 0 0 auto !important;
  color: $kui-color-background;
}

:deep(.kong-ui-app-layout-content-inner) {
  position: relative;
  min-height: 100%;
  padding: 32px 40px !important;

  @media (max-width: 760px) {
    padding: $kui-space-60 !important;
  }
}

@media (max-width: 640px) {
  :deep(.kong-ui-entity-base-table .toolbar-container) {
    flex-wrap: wrap;
    gap: $kui-space-40;
  }

  :deep(.kong-ui-entity-base-table .toolbar-button-container) {
    margin-left: 0;
  }
}

:deep(.json-content.k-code-block) {
  border-top-left-radius: $kui-border-radius-0 !important;
  border-top-right-radius: $kui-border-radius-0 !important;
}
</style>
