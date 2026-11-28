<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, errMsg } from '../api'
import type { Timeline } from '../types'
import { renderMarkdown } from '../lib/markdown'
import { formatDay } from '../lib/format'

const timelines = ref<Timeline[] | null>(null)
const error = ref('')
const query = ref('')
const sort = ref<'updated' | 'created' | 'title'>('updated')

// shortcut: filters the full public list in the browser; move search/sort to the API when there are thousands of timelines.
const shown = computed(() => {
  const q = query.value.trim().toLowerCase()
  const list = (timelines.value ?? []).filter(
    (t) => !q || `${t.title} ${t.description} ${t.ownerName}`.toLowerCase().includes(q),
  )
  if (sort.value === 'title') return list.sort((a, b) => a.title.localeCompare(b.title))
  const key = sort.value === 'created' ? 'createdAt' : 'updatedAt'
  return list.sort((a, b) => b[key].localeCompare(a[key]))
})

// an update on the creation day is not worth a second line
const wasUpdated = (t: Timeline) => formatDay(t.updatedAt) !== formatDay(t.createdAt)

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
      <p class="invite">
        Anyone can tell a story here.
        <RouterLink to="/create" class="btn btn-primary">Start your own timeline</RouterLink>
      </p>
    </header>

    <main>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-else-if="!timelines" class="muted" aria-live="polite">Loading timelines…</p>
      <p v-else-if="!timelines.length" class="empty">
        Nothing to see yet. The first timeline will appear here as soon as it is created.
      </p>
      <template v-else>
      <div class="tools">
        <input v-model="query" type="search" placeholder="Search timelines" aria-label="Search timelines" />
        <select v-model="sort" aria-label="Sort by">
          <option value="updated">Recently updated</option>
          <option value="created">Newest</option>
          <option value="title">Title A–Z</option>
        </select>
      </div>
      <p v-if="!shown.length" class="empty" aria-live="polite">No timeline matches "{{ query }}".</p>
      <ul v-else class="cards">
        <li v-for="t in shown" :key="t.id">
          <RouterLink :to="`/t/${t.slug}`" class="card">
            <h2>{{ t.title }}</h2>
            <div v-if="t.description" class="desc md" v-html="renderMarkdown(t.description, { links: false })"></div>
            <p class="count">{{ t.eventCount ?? 0 }} {{ t.eventCount === 1 ? 'event' : 'events' }}</p>
            <p class="meta">
              Created {{ formatDay(t.createdAt) }}<template v-if="t.ownerName"> by {{ t.ownerName }}</template
              ><template v-if="wasUpdated(t)"><br />Updated {{ formatDay(t.updatedAt) }}</template>
            </p>
          </RouterLink>
        </li>
      </ul>
      </template>
    </main>
  </div>
</template>

<style scoped>
.page {
  max-width: 64rem;
  margin: 0 auto;
  width: 100%;
  padding: clamp(3rem, 10vw, 7rem) 1.25rem 4rem;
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
.invite {
  margin-top: 1.25rem;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.75rem 1rem;
  color: var(--muted);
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
.tools {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 0.75rem;
  margin-bottom: 1.5rem;
}
@media (max-width: 30rem) {
  .tools {
    grid-template-columns: 1fr;
  }
}
.meta {
  font-size: 0.8125rem;
  color: var(--muted);
}
.count {
  margin-top: auto;
  padding-top: 0.5rem;
  font-family: var(--serif);
  font-style: italic;
  color: var(--accent);
}
</style>
