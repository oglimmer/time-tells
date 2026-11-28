<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errMsg } from '../api'
import type { Timeline } from '../types'

const timelines = ref<Timeline[] | null>(null)
const error = ref('')
const confirmId = ref<string | null>(null)
const busy = ref(false)

onMounted(async () => {
  try {
    timelines.value = await api.timelines()
  } catch (e) {
    error.value = errMsg(e, 'Your timelines could not be loaded.')
  }
})

async function remove(t: Timeline) {
  busy.value = true
  error.value = ''
  try {
    await api.deleteTimeline(t.id)
    timelines.value = timelines.value!.filter((x) => x.id !== t.id)
    confirmId.value = null
  } catch (e) {
    error.value = errMsg(e, `"${t.title}" could not be deleted.`)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="head">
    <h1>Your timelines</h1>
    <RouterLink to="/admin/timelines/new" class="btn btn-primary">New timeline</RouterLink>
  </div>

  <p v-if="error" class="error" role="alert">{{ error }}</p>

  <p v-if="!timelines && !error" class="muted" aria-live="polite">Loading…</p>

  <div v-else-if="timelines && !timelines.length" class="empty">
    <h2>Start your first timeline</h2>
    <p>A timeline is a page of events in date order. Give it a title, then add events with text and pictures.</p>
    <RouterLink to="/admin/timelines/new" class="btn btn-primary">Create a timeline</RouterLink>
  </div>

  <ul v-else-if="timelines" class="rows">
    <li v-for="t in timelines" :key="t.id" class="row">
      <div class="info">
        <RouterLink :to="`/admin/timelines/${t.id}`" class="title">{{ t.title }}</RouterLink>
        <span class="meta">/t/{{ t.slug }}, {{ t.eventCount ?? 0 }} {{ t.eventCount === 1 ? 'event' : 'events' }}</span>
      </div>
      <div v-if="confirmId === t.id" class="actions confirm" role="group" :aria-label="`Confirm deleting ${t.title}`">
        <span>Delete this timeline and all its events?</span>
        <button type="button" class="btn btn-danger-solid" :disabled="busy" @click="remove(t)">Delete</button>
        <button type="button" class="btn" :disabled="busy" @click="confirmId = null">Cancel</button>
      </div>
      <div v-else class="actions">
        <RouterLink :to="`/admin/timelines/${t.id}`" class="btn">Edit</RouterLink>
        <RouterLink :to="`/t/${t.slug}`" class="btn">View page</RouterLink>
        <button type="button" class="btn btn-danger" @click="confirmId = t.id">Delete</button>
      </div>
    </li>
  </ul>
</template>

<style scoped>
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  flex-wrap: wrap;
  margin-bottom: 1.5rem;
}
h1 {
  font-size: 2rem;
}
.muted {
  color: var(--muted);
}
.error {
  margin-bottom: 1rem;
}
.empty {
  display: grid;
  justify-items: start;
  gap: 0.75rem;
  padding: 2.5rem 2rem;
  border: 1px dashed var(--rule);
  border-radius: var(--radius);
}
.empty h2 {
  font-size: 1.5rem;
}
.empty p {
  color: var(--muted);
  max-width: var(--measure);
}
.rows {
  list-style: none;
  margin: 0;
  padding: 0;
  border-top: 1px solid var(--rule);
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem 1.5rem;
  flex-wrap: wrap;
  padding: 0.9rem 0;
  border-bottom: 1px solid var(--rule);
}
.info {
  display: grid;
  min-width: 0;
}
.title {
  font-family: var(--serif);
  font-size: 1.25rem;
  color: var(--ink);
  text-decoration: none;
}
.title:hover {
  text-decoration: underline;
}
.meta {
  font-size: 0.875rem;
  color: var(--muted);
  overflow-wrap: anywhere;
}
.actions {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.confirm span {
  font-size: 0.875rem;
  color: var(--danger);
}
</style>
