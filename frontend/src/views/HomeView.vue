<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errMsg } from '../api'
import type { Timeline } from '../types'
import { renderMarkdown } from '../lib/markdown'

const timelines = ref<Timeline[] | null>(null)
const error = ref('')

onMounted(async () => {
  try {
    timelines.value = await api.publicTimelines()
  } catch (e) {
    error.value = errMsg(e, 'The timelines could not be loaded.')
  }
})
</script>

<template>
  <div class="page">
    <header class="masthead">
      <h1 class="wordmark">Time Tells</h1>
      <p class="tagline">Stories told in the order they happened.</p>
    </header>

    <main>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-else-if="!timelines" class="muted" aria-live="polite">Loading timelines…</p>
      <p v-else-if="!timelines.length" class="empty">
        Nothing to see yet. The first timeline will appear here as soon as it is created.
      </p>
      <ul v-else class="cards">
        <li v-for="t in timelines" :key="t.id">
          <RouterLink :to="`/t/${t.slug}`" class="card">
            <h2>{{ t.title }}</h2>
            <div v-if="t.description" class="desc md" v-html="renderMarkdown(t.description, { links: false })"></div>
            <p class="count">{{ t.eventCount ?? 0 }} {{ t.eventCount === 1 ? 'event' : 'events' }}</p>
          </RouterLink>
        </li>
      </ul>
    </main>

    <footer class="foot">
      <RouterLink to="/admin">Admin</RouterLink>
    </footer>
  </div>
</template>

<style scoped>
.page {
  max-width: 64rem;
  margin: 0 auto;
  padding: clamp(3rem, 10vw, 7rem) 1.25rem 2rem;
  min-height: 100vh;
  display: flex;
  flex-direction: column;
}
.masthead {
  margin-bottom: clamp(2.5rem, 7vw, 4.5rem);
  padding-left: 1.25rem;
  border-left: 2px solid var(--accent);
}
.wordmark {
  font-size: clamp(2.75rem, 8vw, 4.5rem);
  font-weight: 400;
  letter-spacing: -0.02em;
}
.tagline {
  margin-top: 0.5rem;
  font-family: var(--serif);
  font-style: italic;
  font-size: 1.25rem;
  color: var(--muted);
}
main {
  flex: 1;
}
.muted,
.empty {
  color: var(--muted);
  max-width: var(--measure);
}
.cards {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(17rem, 1fr));
  gap: 1.25rem;
}
.card {
  display: flex;
  flex-direction: column;
  gap: 0.6rem;
  height: 100%;
  padding: 1.5rem 1.5rem 1.25rem;
  background: var(--surface);
  border: 1px solid var(--rule);
  border-radius: var(--radius);
  color: inherit;
  text-decoration: none;
  transition: border-color 0.15s, box-shadow 0.15s;
}
.card:hover {
  border-color: var(--accent);
  box-shadow: var(--shadow);
}
.card h2 {
  font-size: 1.5rem;
}
.desc {
  color: var(--muted);
  display: -webkit-box;
  -webkit-line-clamp: 3;
  line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.count {
  margin-top: auto;
  padding-top: 0.5rem;
  font-family: var(--serif);
  font-style: italic;
  color: var(--accent);
}
.foot {
  margin-top: 4rem;
  font-size: 0.875rem;
}
.foot a {
  color: var(--muted);
}
</style>
