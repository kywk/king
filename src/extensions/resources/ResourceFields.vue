<script setup lang="ts">
defineProps<{ fields: Record<string, string | number> }>()
</script>

<template>
  <dl class="resource-fields">
    <div
      v-for="(value, label) in fields"
      :key="label"
      class="resource-field"
    >
      <dt>{{ label }}</dt>
      <dd>
        <slot
          :label="label"
          :value="value"
        >
          {{ value }}
        </slot>
      </dd>
    </div>
  </dl>
</template>

<style scoped lang="scss">
.resource-fields {
  margin: 0;
  font-size: $kui-font-size-30;
  overflow-wrap: anywhere;
}

.resource-field {
  display: grid;
  grid-template-columns: minmax(0, min(36%, 16rem)) minmax(0, 1fr);
  align-items: baseline;
  gap: $kui-space-60;
  padding-block: $kui-space-50;

  & + & {
    border-top: 1px solid $kui-color-border;
  }

  @media (max-width: 600px) {
    grid-template-columns: minmax(0, 1fr);
    gap: $kui-space-20;
  }
}

dt {
  color: $kui-color-text-neutral-stronger;
  font-weight: $kui-font-weight-bold;
}

dd {
  margin: 0;
  font-variant-numeric: tabular-nums;
}
</style>
