<template>
  <PageHeader title="Overview" />
  <section class="info-container">
    <KCard :title="t('overview.info.gateway.title')">
      <ResourceFields :fields="gateway" />
    </KCard>
    <KCard :title="t('overview.info.node.title')">
      <ResourceFields :fields="node" />
    </KCard>
    <KCard :title="t('overview.info.port.title')">
      <ResourceFields :fields="ports" />
    </KCard>
    <KCard :title="t('overview.info.datastore.title')">
      <ResourceFields :fields="datastore" />
    </KCard>
    <KCard
      v-if="environment"
      title="Environment"
    >
      <ResourceFields :fields="access" />
    </KCard>
  </section>
  <KCard
    title="Resources"
    class="resource-card"
  >
    <ul class="resource-list">
      <li
        v-for="resource in resources"
        :key="resource.title"
        class="resource-item"
      >
        <a
          class="resource-link"
          :href="resource.link"
          rel="noopener"
          target="_blank"
        >
          <component
            :is="resource.icon"
            :color="KUI_COLOR_TEXT_PRIMARY_STRONG"
          />
          <div class="resource-info">
            <span class="resource-title">{{ resource.title }}</span>
            <span class="resource-description">{{ resource.description }}</span>
          </div>
        </a>
      </li>
    </ul>
  </KCard>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import {
  FlagIcon,
  BrainIcon,
  PlugIcon,
  KongIcon,
} from '@kong/icons'
import ResourceFields from '@/extensions/resources/ResourceFields.vue'
import { environment, environmentLabel, mayWrite } from '@/extensions/session'
import { useI18n } from '@/composables/useI18n'
import { useInfoStore } from '@/stores/info'
import { formatVersion } from '@/utils'
import { KUI_COLOR_TEXT_PRIMARY_STRONG } from '@kong/design-tokens'

defineOptions({
  name: 'ManagerOverview',
})

const { t } = useI18n()
const infoStore = useInfoStore()

const version = computed(() => infoStore.kongVersion ? `${formatVersion(infoStore.kongVersion)}.x` : 'latest')
const gateway = computed(() => ({
  [t('overview.info.gateway.edition')]: infoStore.kongEdition ?? 'Unknown',
  [t('overview.info.gateway.version')]: infoStore.kongVersion ?? 'Unknown',
}))
// Keep the BFF's restricted root projection. Never infer listeners from the UI origin.
const masked = 'Hidden by policy'
const node = computed(() => ({
  [t('overview.info.node.address')]: masked,
  [t('overview.info.node.hostname')]: masked,
}))
const ports = computed(() => ({
  [t('overview.info.port.port')]: masked,
  [t('overview.info.port.ssl')]: masked,
  [t('overview.info.port.proxy')]: masked,
  [t('overview.info.port.proxy.ssl')]: masked,
}))
const datastore = computed(() => ({
  [t('overview.info.datastore.type')]: infoStore.infoConfig.database ?? 'Unknown',
  [t('overview.info.datastore.user')]: masked,
  [t('overview.info.datastore.host')]: masked,
  [t('overview.info.datastore.port')]: masked,
  [t('overview.info.datastore.ssl')]: masked,
}))
const access = computed(() => ({
  Name: environment.value ? environmentLabel(environment.value) : '',
  'Node role': infoStore.infoConfig.role ?? 'Unknown',
  'Write access': ['service', 'route', 'plugin', 'consumer'].filter(mayWrite).map(entity => entity + 's').join(', ') || 'Read only',
}))
const resources = computed(() => [
  {
    link: `https://docs.konghq.com/gateway/${version.value}`,
    icon: FlagIcon,
    title: t('overview.resource.intro.title'),
    description: t('overview.resource.intro.description'),
  },
  {
    link: `https://docs.konghq.com/gateway/${version.value}/get-started`,
    icon: BrainIcon,
    title: t('overview.resource.start.title'),
    description: t('overview.resource.start.description'),
  },
  {
    link: 'https://docs.konghq.com/hub',
    icon: PlugIcon,
    title: t('overview.resource.plugin.title'),
    description: t('overview.resource.plugin.description'),
  },
  {
    link: 'https://discuss.konghq.com/',
    icon: KongIcon,
    title: t('overview.resource.discuss.title'),
    description: t('overview.resource.discuss.description'),
  },
])
</script>

<style scoped lang="scss">
$card-spacing: 32px;

.info-container {
  display: grid;
  grid-template-columns: 1fr 1fr;
  grid-gap: $card-spacing;
  margin-bottom: $card-spacing;
}

.resource-card {
  padding: 0;
  margin-bottom: $card-spacing;
  gap: 0;

  :deep(.card-header) {
    padding: $kui-space-80;
  }
}

.resource-list {
  list-style: none;
  padding: 0;
  margin: 0;
  display: grid;
  grid-template-columns: 1fr 1fr;
  border-top: 1px solid $kui-color-border;
}

.resource-item {
  .resource-link {
    display: flex;
    align-items: center;
    border-bottom: 1px solid $kui-color-border;
    transition: background-color 0.3s;
    padding: 16px $kui-space-80;
    text-decoration: none;
    color: inherit;
    height: 100%;

    &:hover {
      background-color: $kui-color-background-primary-weakest;
    }
  }

  &:nth-child(odd) .resource-link {
    border-right: 1px solid $kui-color-border;
  }

  &:nth-last-child(-n+2) .resource-link {
    border-bottom: none;
  }

  .resource-info {
    display: flex;
    flex-direction: column;
    margin-left: 12px;
  }

  .resource-title {
    color: $kui-color-text-primary-strong;
    font-size: 14px;
    font-weight: bold;
    margin-bottom: 6px;
  }

  .resource-description {
    color: $kui-color-text-neutral-stronger;
    font-size: 12px;
  }
}
@media (max-width: 850px) {
  .info-container, .resource-list {
    grid-template-columns: minmax(0, 1fr);
  }

  .info-container {
    gap: $kui-space-60;
    margin-bottom: $kui-space-60;
  }

  .resource-item:nth-child(odd) .resource-link {
    border-right: 0;
  }

  .resource-item:not(:last-child) .resource-link {
    border-bottom: 1px solid $kui-color-border;
  }
}
</style>
