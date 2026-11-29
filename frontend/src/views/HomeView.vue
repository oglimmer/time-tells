<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { api, errMsg } from '../api'
import type { Timeline } from '../types'
import { renderMarkdown } from '../lib/markdown'
import { localizeTimeline } from '../lib/lang'
import LangSwitch from '../components/LangSwitch.vue'
import { formatYear, yearTicks } from '../lib/format'

const timelines = ref<Timeline[] | null>(null)
const error = ref('')
const query = ref('')
const sort = ref<'updated' | 'created' | 'title' | 'history'>('updated')

// shortcut: filters the full public list in the browser; move search/sort to the API when there are thousands of timelines.
const shown = computed(() => {
  const q = query.value.trim().toLowerCase()
  const list = (timelines.value ?? []).map((t) => localizeTimeline(t)).filter(
    (t) => !q || `${t.title} ${t.description} ${t.ownerName}`.toLowerCase().includes(q),
  )
  if (sort.value === 'title') return list.sort((a, b) => a.title.localeCompare(b.title))
  if (sort.value === 'history') return list.sort((a, b) => (a.firstYear ?? Infinity) - (b.firstYear ?? Infinity))
  const key = sort.value === 'created' ? 'createdAt' : 'updatedAt'
  return list.sort((a, b) => b[key].localeCompare(a[key]))
})

// Rows currently on screen. The scale fits them, so it zooms in or out as you scroll or search.
const onScreen = ref(new Set<string>())
const head = ref<HTMLElement | null>(null)
let io: IntersectionObserver | null = null
// Made once the head exists: rows hidden under the sticky head do not count as on screen.
watch(head, (el) => {
  if (!el || io || !('IntersectionObserver' in window)) return
  const top = getComputedStyle(el).position === 'sticky' ? el.offsetHeight : 0
  io = new IntersectionObserver(
    (entries) => {
      const s = new Set(onScreen.value)
      for (const e of entries) {
        const id = (e.target as HTMLElement).dataset.id!
        if (e.isIntersecting) s.add(id)
        else s.delete(id)
      }
      onScreen.value = s
    },
    { rootMargin: `-${top}px 0px 0px 0px` },
  )
  document.querySelectorAll('.rows > li').forEach((li) => io!.observe(li))
}, { flush: 'post' })
const watchRow = (el: unknown) => el && io?.observe(el as Element) // observing twice is a no-op
onBeforeUnmount(() => io?.disconnect())

// One shared year scale, so each bar shows where its story sits in history.
const domain = computed(() => {
  const visible = shown.value.filter((t) => onScreen.value.has(t.id) && t.firstYear != null)
  const years = (visible.length ? visible : shown.value).flatMap((t) => (t.firstYear == null ? [] : [t.firstYear, t.lastYear!]))
  if (!years.length) return null
  const min = Math.min(...years)
  const max = Math.max(...years)
  const pad = Math.max((max - min) * 0.04, 1)
  return { lo: min - pad, hi: max + pad, ticks: yearTicks(min, max).filter((y) => y >= min - pad && y <= max + pad) }
})
const pct = (y: number) => ((y - domain.value!.lo) / (domain.value!.hi - domain.value!.lo)) * 100
const span = (t: Timeline) =>
  t.firstYear === t.lastYear ? formatYear(t.firstYear!) : `${formatYear(t.firstYear!)}–${formatYear(t.lastYear!)}`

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
    <LangSwitch v-if="timelines" :timelines="timelines" class="lang" />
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
        <div ref="head" class="head">
          <div class="tools">
            <input v-model="query" type="search" placeholder="Search timelines" aria-label="Search timelines" />
            <select v-model="sort" aria-label="Sort by">
              <option value="updated">Recently updated</option>
              <option value="created">Newest</option>
              <option value="history">Earliest in history</option>
              <option value="title">Title A–Z</option>
            </select>
          </div>
          <div v-if="domain" class="ruler" aria-hidden="true">
            <span v-for="y in domain.ticks" :key="y" :style="{ left: `${pct(y)}%`, translate: pct(y) < 8 ? 0 : pct(y) > 92 ? '-100% 0' : '-50% 0' }">{{ formatYear(y) }}</span>
          </div>
        </div>

        <p v-if="!shown.length" class="empty" aria-live="polite">No timeline matches "{{ query }}".</p>
        <div v-else class="body">
        <div v-if="domain" class="grid" aria-hidden="true">
          <div><span v-for="y in domain.ticks" :key="y" :style="{ left: `${pct(y)}%` }"></span></div>
        </div>
        <ul class="rows">
          <li v-for="(t, i) in shown" :key="t.id" :ref="watchRow" :data-id="t.id" :lang="t.lang" :style="{ '--i': Math.min(i, 12) }">
            <RouterLink :to="`/t/${t.slug}`" class="row">
              <div class="text">
                <h2>{{ t.title }}</h2>
                <div v-if="t.description" class="desc md" v-html="renderMarkdown(t.description, { links: false })"></div>
                <p class="meta">
                  <span v-if="t.firstYear != null" class="meta-years">{{ span(t) }}, </span>{{ t.eventCount ?? 0 }} {{ t.eventCount === 1 ? 'event' : 'events' }}<template v-if="t.ownerName">, by {{ t.ownerName }}</template>
                </p>
              </div>
              <div class="track">
                <template v-if="domain">
                  <i v-for="y in domain.ticks" :key="y" class="tick" :style="{ left: `${pct(y)}%` }"></i>
                </template>
                <template v-if="t.firstYear != null && domain">
                  <span
                    class="years"
                    :class="{ end: pct(t.firstYear) > 65 }"
                    :style="pct(t.firstYear) > 65 ? { right: `${100 - pct(t.lastYear!)}%` } : { left: `${pct(t.firstYear)}%` }"
                    >{{ span(t) }}</span
                  >
                  <span
                    class="bar"
                    :style="{ left: `${pct(t.firstYear)}%`, width: `${pct(t.lastYear!) - pct(t.firstYear)}%` }"
                  ></span>
                </template>
                <span v-else class="years none">No events yet</span>
              </div>
            </RouterLink>
          </li>
        </ul>
        </div>
      </template>
    </main>
  </div>
</template>

<style scoped>
.page {
  --ease: cubic-bezier(0.2, 0.7, 0.2, 1);
  --text-col: minmax(0, 22rem);
  --col-gap: clamp(1.5rem, 4vw, 3rem);
  max-width: 72rem;
  margin: 0 auto;
  width: 100%;
  padding: clamp(3rem, 10vw, 7rem) 1.25rem 4rem;
  position: relative;
}
/* top right, where the timeline pages have it */
.lang {
  position: absolute;
  top: 1rem;
  right: 1.25rem;
}

/* Masthead: the wordmark is the one big gesture; everything else stays quiet. */
.masthead {
  display: grid;
  grid-template-columns: 1fr auto;
  align-items: end;
  gap: 0.5rem 2rem;
  margin-bottom: clamp(3rem, 8vw, 5.5rem);
}
.wordmark {
  grid-column: 1 / -1;
  font-size: clamp(3.5rem, 12vw, 8rem);
  font-weight: 350;
  font-variation-settings: 'opsz' 72;
  letter-spacing: -0.04em;
  line-height: 0.9;
}
.tagline {
  font-family: var(--serif);
  font-style: italic;
  font-size: clamp(1.125rem, 2.4vw, 1.5rem);
  color: var(--muted);
}
.invite {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 0.75rem 1rem;
  color: var(--muted);
}
.muted,
.empty {
  color: var(--muted);
  max-width: var(--measure);
}
.empty {
  padding-top: 1.5rem;
}

/* Sticky head: search on the text column, the year ruler on the track column. */
.head {
  position: sticky;
  top: 0;
  z-index: 2;
  display: grid;
  grid-template-columns: var(--text-col) 1fr;
  gap: var(--col-gap);
  align-items: end;
  padding: 1rem 0 0.75rem;
  background: var(--paper);
  border-bottom: 1px solid var(--ink);
}
.tools {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 0.5rem;
}
.ruler {
  position: relative;
  height: 1.5rem;
  font-family: var(--serif);
  font-size: 0.9375rem;
  font-variant-numeric: oldstyle-nums;
  color: var(--muted);
}
/* labels center on their gridline; near an edge they anchor inward so they stay on screen */
.ruler span,
.grid span,
.tick,
.years {
  transition: left 0.5s var(--ease), right 0.5s var(--ease), translate 0.5s var(--ease);
}
.ruler span {
  position: absolute;
  bottom: 0;
  white-space: nowrap;
}

/* Rows: the track column carries faint year gridlines that line up with the ruler. */
/* Year gridlines behind all rows, lined up with the ruler. */
.body {
  position: relative;
}
.grid {
  position: absolute;
  inset: 0;
  display: grid;
  grid-template-columns: var(--text-col) 1fr;
  gap: var(--col-gap);
  pointer-events: none;
}
.grid div {
  grid-column: 2;
  position: relative;
}
.grid span {
  position: absolute;
  inset-block: 0;
  border-left: 1px solid var(--rule);
}
.rows {
  position: relative;
  list-style: none;
  margin: 0;
  padding: 0;
}
.rows li + li {
  border-top: 1px solid var(--rule);
}
.row {
  display: grid;
  grid-template-columns: var(--text-col) 1fr;
  gap: var(--col-gap);
  color: inherit;
  text-decoration: none;
}
.text {
  display: grid;
  gap: 0.35rem;
  padding: 1.5rem 0;
}
.row h2 {
  font-size: 1.5rem;
  text-decoration: underline transparent 1px;
  text-underline-offset: 0.15em;
  transition: text-decoration-color 0.15s;
}
.row:hover h2 {
  text-decoration-color: currentColor;
}
.desc {
  color: var(--muted);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.meta {
  font-size: 0.8125rem;
  color: var(--muted);
}
.track {
  position: relative;
  overflow: clip; /* bars of rows off screen may sit outside the current scale */
  min-height: 4rem;
}
.tick,
.meta-years {
  display: none;
}
.years {
  position: absolute;
  top: 1.55rem;
  font-family: var(--serif);
  font-size: 1.0625rem;
  font-variant-numeric: oldstyle-nums;
  color: var(--accent);
  white-space: nowrap;
  padding: 0 0.4rem;
  background: var(--paper);
}
.years.none {
  left: 0;
  font-style: italic;
  color: var(--muted);
}
.bar {
  position: absolute;
  top: 3.3rem;
  min-width: 0.6rem;
  height: 0.35rem;
  border-radius: 1rem;
  background: var(--accent);
  transform-origin: left;
  transition: height 0.15s, top 0.15s, left 0.5s var(--ease), width 0.5s var(--ease);
}
.row:hover .bar {
  top: 3.175rem;
  height: 0.6rem;
}

/* The one orchestrated moment: on load each bar grows out from its first year. */
@media (prefers-reduced-motion: no-preference) {
  .bar {
    animation: grow 0.9s cubic-bezier(0.2, 0.7, 0.2, 1) backwards;
    animation-delay: calc(var(--i) * 70ms + 150ms);
  }
}
@media (prefers-reduced-motion: reduce) {
  .bar,
  .ruler span,
  .grid span,
  .tick,
  .years {
    transition: none;
  }
}
@keyframes grow {
  from {
    transform: scaleX(0);
  }
}

/* Phone: one row per timeline; the bar sits on a thin scale right under the title. */
@media (max-width: 46rem) {
  .masthead {
    grid-template-columns: 1fr;
  }
  .wordmark {
    font-size: 17vw;
  }
  .invite {
    justify-content: flex-start;
    margin-top: 0.75rem;
  }
  .head {
    position: static;
    grid-template-columns: 1fr;
    gap: 1rem;
  }
  .grid {
    display: none;
  }
  .row {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    padding: 1.25rem 0;
  }
  .text {
    display: contents;
  }
  .row h2 {
    font-size: 1.375rem;
  }
  .track {
    order: 1;
    min-height: 0;
    height: 0.75rem;
    margin: 0.2rem 0 0.15rem;
  }
  .track::before {
    content: '';
    position: absolute;
    inset: 50% 0 auto;
    border-top: 1px solid var(--rule);
  }
  .tick {
    display: block;
    position: absolute;
    inset-block: 0.1rem;
    border-left: 1px solid var(--rule);
  }
  .years {
    display: none;
  }
  .bar,
  .row:hover .bar {
    top: 0.2rem;
    height: 0.35rem;
  }
  .desc {
    order: 2;
  }
  .meta {
    order: 3;
  }
  .meta-years {
    display: inline;
    font-family: var(--serif);
    font-size: 0.9375rem;
    color: var(--accent);
  }
}
@media (max-width: 30rem) {
  .tools {
    grid-template-columns: 1fr;
  }
}
</style>
