<script setup lang="ts">
import LicenseList from '../components/LicenseList.vue'
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { errMsg, errStatus, imageUrl } from '../api'
import { formatEventDate } from '../lib/format'
import { cachedTimeline, fetchTimeline } from '../lib/timelineCache'
import { renderMarkdown } from '../lib/markdown'
import type { TimelineDetail } from '../types'
import LangSwitch from '../components/LangSwitch.vue'
import { localize } from '../lib/lang'

const props = defineProps<{ slug: string }>()

const route = useRoute()
const raw = ref<TimelineDetail | null>(null)
const timeline = computed(() => raw.value && localize(raw.value))
const notFound = ref(false)
const error = ref('')
const list = ref<HTMLOListElement | null>(null)
const reveal = ref(false)
let observer: IntersectionObserver | null = null

const span = computed(() => {
  const ev = timeline.value?.events ?? []
  if (!ev.length) return ''
  const first = ev[0].eventDate.slice(0, 4)
  const last = ev[ev.length - 1].eventDate.slice(0, 4)
  const years = first === last ? `in ${+first}` : `from ${+first} to ${+last}`
  return `${ev.length} ${ev.length === 1 ? 'event' : 'events'}, ${years}`
})

async function load() {
  const cached = cachedTimeline(props.slug)
  raw.value = cached ?? null
  notFound.value = false
  error.value = ''
  try {
    if (!cached) raw.value = await fetchTimeline(props.slug)
    await nextTick()
    // reveal only on the first visit: coming back from a story the cards must be settled for the zoom back
    if (!cached) observe()
    returnTo()
  } catch (e) {
    if (errStatus(e) === 404) notFound.value = true
    else error.value = errMsg(e, 'This timeline could not be loaded.')
  }
}

function observe() {
  observer?.disconnect()
  const motionOk = window.matchMedia('(prefers-reduced-motion: no-preference)').matches
  if (!list.value || !motionOk || !('IntersectionObserver' in window)) return
  reveal.value = true
  observer = new IntersectionObserver(
    (entries) => {
      for (const e of entries) {
        if (!e.isIntersecting) continue
        e.target.classList.add('seen')
        observer?.unobserve(e.target)
      }
    },
    { rootMargin: '0px 0px -10% 0px' },
  )
  list.value.querySelectorAll('.entry').forEach((el) => observer!.observe(el))
}

// Coming back from a story page: jump to that entry and show it without waiting for the reveal.
function returnTo() {
  if (!route.hash) return
  const el = document.getElementById(route.hash.slice(1))
  if (!el) return window.scrollTo({ top: 0 })
  el.classList.add('seen')
  el.scrollIntoView({ block: 'start', behavior: 'instant' })
}

watch(() => props.slug, load, { immediate: true })
watch(() => timeline.value?.title, (t) => t && (document.title = `${t} · Time Tells`))
onBeforeUnmount(() => {
  observer?.disconnect()
  document.title = 'Time Tells'
})
</script>

<template>
  <div class="page">
    <nav class="top">
      <RouterLink to="/">All timelines</RouterLink>
      <LangSwitch v-if="raw" :timelines="[raw]" />
    </nav>

    <main v-if="notFound" class="state">
      <h1>No timeline here</h1>
      <p>There is no timeline at this address. It may have been renamed or removed.</p>
      <RouterLink to="/">See all timelines</RouterLink>
    </main>

    <main v-else-if="error" class="state">
      <p class="error" role="alert">{{ error }}</p>
    </main>

    <main v-else-if="!timeline" class="state" aria-live="polite">
      <p class="muted">Loading…</p>
    </main>

    <main v-else :lang="timeline.lang">
      <header class="hero">
        <h1>{{ timeline.title }}</h1>
        <div v-if="timeline.description" class="lede md" v-html="renderMarkdown(timeline.description)"></div>
        <p v-if="span" class="span">{{ span }}</p>
      </header>

      <p v-if="!timeline.events.length" class="state muted">No events have been added to this timeline yet.</p>

      <ol v-else ref="list" class="spine" :class="{ reveal }">
        <li
          v-for="(ev, i) in timeline.events"
          :id="`e-${ev.id}`"
          :key="ev.id"
          class="entry"
          :class="i % 2 ? 'right' : 'left'">
          <time class="when" :datetime="ev.eventDate">{{ formatEventDate(ev.eventDate, ev.datePrecision) }}</time>
          <span class="marker" aria-hidden="true"></span>
          <article class="card">
            <img
              v-if="ev.imageId"
              :src="imageUrl(ev.imageId)"
              :alt="ev.title"
              loading="lazy"
              decoding="async"
            />
            <div class="text">
              <h2>{{ ev.title }}</h2>
              <div v-if="ev.body" class="body md" v-html="renderMarkdown(ev.body)"></div>
              <LicenseList v-if="ev.licenses?.length" :licenses="ev.licenses" />
              <RouterLink v-if="ev.story?.length" class="more" :to="`/t/${slug}/e/${ev.id}`">Read the full story</RouterLink>
            </div>
          </article>
        </li>
      </ol>
    </main>
  </div>
</template>

<style scoped>
.page {
  --gutter: 3.5rem;
  max-width: 68rem;
  margin: 0 auto;
  padding: 1.5rem 1.25rem 6rem;
}
.top {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: 0.5rem 1.5rem;
  font-size: 0.875rem;
}
.top a {
  color: var(--muted);
}
.state {
  max-width: var(--measure);
  margin: 6rem auto;
  display: grid;
  gap: 1rem;
  text-align: center;
}
.state h1 {
  font-size: 2.25rem;
}
.muted {
  color: var(--muted);
}

/* Hero */
.hero {
  max-width: 42rem;
  margin: clamp(3rem, 10vw, 6.5rem) auto clamp(3rem, 8vw, 5rem);
  text-align: center;
}
.hero h1 {
  font-size: clamp(2.5rem, 7vw, 4.25rem);
  font-weight: 400;
  letter-spacing: -0.02em;
}
.lede {
  margin: 1.25rem auto 0;
  max-width: var(--measure);
  font-family: var(--serif);
  font-size: 1.25rem;
  line-height: 1.6;
  color: var(--muted);
}
.span {
  margin-top: 1.75rem;
  font-family: var(--serif);
  font-style: italic;
  color: var(--accent);
}
/* the spine starts here: a short stub leading from the hero into the list */
.span::after {
  content: '';
  display: block;
  width: 1px;
  height: 3rem;
  margin: 1.25rem auto 0;
  background: var(--accent);
}

/* Spine */
.spine {
  position: relative;
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: clamp(2.5rem, 6vw, 4.5rem);
}
.spine::before {
  content: '';
  position: absolute;
  top: 0;
  bottom: 0;
  left: 50%;
  width: 1px;
  background: var(--rule);
}
.entry {
  position: relative;
  scroll-margin-top: 18vh;
  display: grid;
  grid-template-columns: 1fr var(--gutter) 1fr;
  align-items: start;
}
.marker {
  grid-column: 2;
  grid-row: 1;
  justify-self: center;
  margin-top: 0.85rem;
  width: 0.9rem;
  height: 0.9rem;
  border-radius: 50%;
  background: var(--paper);
  border: 2px solid var(--accent);
  box-shadow: 0 0 0 5px var(--paper);
}
.when {
  grid-row: 1;
  font-family: var(--serif);
  font-size: clamp(1.5rem, 3vw, 2.125rem);
  line-height: 1.2;
  font-variant-numeric: oldstyle-nums;
  color: var(--accent);
  padding-top: 0.2rem;
}
.card {
  grid-row: 1;
  background: var(--surface);
  border: 1px solid var(--rule);
  border-radius: var(--radius);
  box-shadow: var(--shadow);
  overflow: hidden;
}
.left .card {
  grid-column: 1;
}
.left .when {
  grid-column: 3;
}
.right .card {
  grid-column: 3;
}
.right .when {
  grid-column: 1;
  text-align: right;
}
.card img {
  width: 100%;
  height: auto;
  max-height: 26rem;
  object-fit: cover;
  background: var(--rule);
}
.text {
  padding: 1.25rem 1.5rem 1.5rem;
}
.card h2 {
  font-size: 1.375rem;
  font-weight: 600;
}
.body {
  margin-top: 0.6rem;
  overflow-wrap: anywhere;
}
.more {
  display: inline-block;
  margin-top: 0.9rem;
  font-weight: 500;
  color: var(--accent);
}
.more:hover {
  text-decoration-thickness: 2px;
}

/* Soft reveal: only applied when JS confirmed motion is welcome */
.reveal .entry {
  opacity: 0;
  transform: translateY(1.25rem);
  transition:
    opacity 0.7s ease-out,
    transform 0.7s cubic-bezier(0.2, 0.7, 0.2, 1);
}
.reveal .entry.seen {
  opacity: 1;
  transform: none;
}
@media (prefers-reduced-motion: reduce) {
  .reveal .entry {
    opacity: 1;
    transform: none;
    transition: none;
  }
}

/* Mobile: spine on the left, single column */
@media (max-width: 720px) {
  .page {
    --gutter: 2rem;
  }
  .hero {
    text-align: left;
  }
  .lede {
    margin-left: 0;
  }
  .span::after {
    margin-left: calc(var(--gutter) / 2);
  }
  .spine::before {
    left: calc(var(--gutter) / 2);
  }
  .spine {
    gap: 2.5rem;
  }
  .entry {
    grid-template-columns: var(--gutter) 1fr;
    row-gap: 0.6rem;
  }
  .marker {
    grid-column: 1;
    margin-top: 0.45rem;
  }
  .left .when,
  .right .when {
    grid-column: 2;
    grid-row: 1;
    text-align: left;
    padding-top: 0;
    font-size: 1.375rem;
  }
  .left .card,
  .right .card {
    grid-column: 2;
    grid-row: 2;
  }
  .text {
    padding: 1rem 1.15rem 1.25rem;
  }
}
</style>
