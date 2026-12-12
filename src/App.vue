<template>
  <AppLayout
    :sidebar-top-items="sidebarItems"
  >
    <template #navbar-right>
      <SessionControls />
    </template>
    <template #sidebar-header>
      <NavbarLogo />
    </template>
    <router-view />
    <MakeAWish />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { AppLayout, type SidebarPrimaryItem } from '@kong-ui-public/app-layout'
import SessionControls from './extensions/SessionControls.vue'
import { registry } from './extensions/registry'
import { canOpen, hasCapability } from './extensions/session'
import NavbarLogo from '@/components/NavbarLogo.vue'
import MakeAWish from '@/components/MakeAWish.vue'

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
    name: 'Plugins',
    to: { name: 'plugin-list' },
    key: 'Plugins',
    active: route.meta?.entity === 'plugin',
  },
  {
    name: 'Consumers',
    to: { name: 'consumer-list' },
    key: 'Consumers',
    active: route.meta?.entity === 'consumer',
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
  padding: 32px 40px 80px !important;
}

:deep(.json-content.k-code-block) {
  border-top-left-radius: $kui-border-radius-0 !important;
  border-top-right-radius: $kui-border-radius-0 !important;
}
</style>
