<template>
  <details v-if="pluginInventory?.length">
    <summary>Plugin availability · {{ baseline.length }} baseline · {{ extra.length }} additional</summary>
    <section
      v-for="group in groups"
      :key="group.title"
    >
      <h3>{{ group.title }}</h3>
      <table>
        <thead>
          <tr>
            <th>Plugin</th>
            <th>Loaded version</th>
            <th>Readable configuration</th>
            <th>Allowed changes by scope</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="row in group.rows"
            :key="row.name"
          >
            <td>{{ row.name }}</td>
            <td>{{ row.loaded ? row.version || 'Unknown' : 'Missing' }}</td>
            <td>{{ row.fields || 'Metadata only' }}</td>
            <td>
              <span v-if="!row.actions.length">Read only</span>
              <div
                v-for="action in row.actions"
                :key="action.id"
              >
                {{ action.id.slice(8) }} · {{ action.scopes?.join(', ') }}
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  </details>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { pluginInventory } from '@/extensions/session'

const baseline = computed(() => pluginInventory.value?.filter(row => !row.extra) ?? [])
const extra = computed(() => pluginInventory.value?.filter(row => row.extra) ?? [])
const groups = computed(() => [
  { title: 'Kong OSS 3.9.5', rows: baseline.value.filter(row => row.loaded) },
  { title: 'Missing plugins', rows: baseline.value.filter(row => !row.loaded) },
  { title: 'Additional plugins', rows: extra.value },
].filter(group => group.rows.length))
</script>

<style scoped lang="scss">
details {
  margin-bottom: $kui-space-50;
}

summary {
  cursor: pointer;
}

section {
  max-height: 40vh;
  overflow: auto;
}

table {
  width: 100%;
}

th, td {
  padding: $kui-space-30;
  text-align: left;
  vertical-align: top;
}
</style>
