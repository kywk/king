<template>
  <p v-if="limits[name]">
    {{ limits[name] }}
  </p>
</template>

<script setup lang="ts">
defineProps<{ name: string }>()

const limits: Record<string, string> = {
  'bot-detection': 'Open Advanced Parameters to set Allow and Deny. Use up to 100 literal values per list, each with 1–128 letters (A–Z, a–z), digits, spaces, underscores, slashes or hyphens.',
  'correlation-id': 'Choose uuid or uuid#counter. Supported headers are Kong-Request-ID, X-Correlation-ID and X-Request-ID.',
  'request-size-limiting': 'Open Advanced Parameters to set an integer payload limit from 1 to 2147483647 in the selected unit.',
}
</script>
