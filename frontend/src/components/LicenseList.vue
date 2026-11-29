<script setup lang="ts">
import type { License } from '../types'

defineProps<{ licenses: License[] }>()
</script>

<template>
  <ul class="licenses">
    <li v-for="(l, i) in licenses" :key="i">
      <span class="kind">{{ l.type === 'image' ? 'Image' : 'Text' }}:</span>
      <a v-if="l.url" :href="l.url" target="_blank" rel="noopener noreferrer nofollow">{{ l.text || l.url }}</a>
      <span v-else>{{ l.text }}</span>
    </li>
  </ul>
</template>

<style scoped>
.licenses {
  list-style: none;
  margin: 0.9rem 0 0;
  padding: 0;
  font-size: 0.8125rem;
  color: var(--muted);
  overflow-wrap: anywhere;
}
.kind {
  margin-right: 0.25rem;
  font-weight: 600;
}
.licenses a {
  color: inherit;
}
</style>
