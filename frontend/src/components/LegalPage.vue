<script setup lang="ts">
defineProps<{ title: string; lastUpdated?: string }>()
</script>

<template>
  <main class="legal">
    <RouterLink to="/" class="back">← All timelines</RouterLink>
    <h1>{{ title }}</h1>
    <p v-if="lastUpdated" class="updated">Last updated {{ lastUpdated }}</p>
    <article class="legal-content">
      <slot />
    </article>
  </main>
</template>

<!-- Not scoped: the styles must reach the slotted legal text. All rules sit under .legal. -->
<style>
.legal {
  max-width: 44rem;
  width: 100%;
  margin: 0 auto;
  padding: clamp(2.5rem, 8vw, 5rem) 1.25rem 4rem;
}
.legal .back {
  font-size: 0.9rem;
  color: var(--muted);
}
.legal h1 {
  margin-top: 1.5rem;
  font-size: clamp(2.25rem, 6vw, 3.25rem);
  font-weight: 400;
}
.legal .updated {
  margin-top: 0.5rem;
  color: var(--muted);
  font-family: var(--serif);
  font-style: italic;
}
.legal-content {
  margin-top: 2rem;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
.legal-content h2 {
  font-size: 1.4rem;
  margin: 2.25rem 0 0.6rem;
  padding-top: 1.25rem;
  border-top: 1px solid var(--rule);
}
.legal-content h3 {
  font-size: 1.15rem;
  margin: 0 0 0.4rem;
}
.legal-content p,
.legal-content ul {
  margin: 0 0 1rem;
}
.legal-content ul {
  padding-left: 1.25rem;
}
.legal-content li + li {
  margin-top: 0.4rem;
}
.legal-content code {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.875em;
  background: var(--accent-soft);
  border-radius: var(--radius-sm);
  padding: 0.1em 0.35em;
}
.legal-content .intro {
  font-size: 1.15rem;
}
.legal-content .info-card {
  margin: 0 0 1rem;
  padding: 1rem 1.25rem;
  background: var(--surface);
  border: 1px solid var(--rule);
  border-radius: var(--radius);
}
.legal-content .info-card p:last-child {
  margin-bottom: 0;
}
</style>
