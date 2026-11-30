<script setup lang="ts">
import LicenseList from '../components/LicenseList.vue'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { errMsg, errStatus, imageUrl } from '../api'
import { formatEventDate } from '../lib/format'
import { cachedTimeline, fetchTimeline } from '../lib/timelineCache'
import { renderMarkdown } from '../lib/markdown'
import type { TimelineDetail } from '../types'
import LangSwitch from '../components/LangSwitch.vue'
import { localize } from '../lib/lang'

const props = defineProps<{ slug: string; eventId: string }>()

const raw = ref<TimelineDetail | null>(null)
const timeline = computed(() => raw.value && localize(raw.value))
const notFound = ref(false)
const error = ref('')

const event = computed(() => timeline.value?.events.find((e) => e.id === props.eventId) ?? null)
// a story block repeating the summary image is shown once, as the hero, with its caption
const heroBlock = computed(() =>
  event.value?.story.find((b) => b.type === 'image' && b.imageId === event.value!.imageId),
)
const back = computed(() => `/t/${props.slug}#e-${props.eventId}`)

async function load() {
  // from the cache when coming from the timeline, so the first render is already the article
  raw.value = cachedTimeline(props.slug) ?? null
  notFound.value = false
  error.value = ''
  try {
    if (!raw.value) raw.value = await fetchTimeline(props.slug)
    if (!event.value) notFound.value = true
  } catch (e) {
    if (errStatus(e) === 404) notFound.value = true
    else error.value = errMsg(e, 'This story could not be loaded.')
  }
}

watch(() => [props.slug, props.eventId], load, { immediate: true })
watch(
  () => event.value && `${event.value.title} · ${timeline.value!.title}`,
  (t) => t && (document.title = t),
)
onBeforeUnmount(() => {
  document.title = 'Time Tells'
})
</script>

<template>
  <div class="page">
    <main v-if="notFound" class="state">
      <h1>No story here</h1>
      <p>There is no story at this address. It may have been renamed or removed.</p>
      <RouterLink to="/">See all timelines</RouterLink>
    </main>

    <main v-else-if="error" class="state">
      <p class="error" role="alert">{{ error }}</p>
    </main>

    <main v-else-if="!timeline || !event" class="state" aria-live="polite">
      <p class="muted">Loading…</p>
    </main>

    <template v-else>
      <nav class="top">
        <RouterLink :to="back">Back to timeline</RouterLink>
        <span class="context">{{ timeline.title }}</span>
        <LangSwitch v-if="raw" :timelines="[raw]" />
      </nav>

      <main :lang="timeline.lang">
        <article>
          <header class="head">
            <time class="when" :datetime="event.eventDate">{{
              formatEventDate(event.eventDate, event.datePrecision)
            }}</time>
            <h1>{{ event.title }}</h1>
            <div v-if="event.body" class="lede md" v-html="renderMarkdown(event.body)"></div>
          </header>

          <figure v-if="event.imageId" class="wide hero">
            <img :src="imageUrl(event.imageId)" :alt="event.title" decoding="async" />
            <figcaption v-if="heroBlock?.type === 'image' && heroBlock.caption">{{ heroBlock.caption }}</figcaption>
          </figure>

          <div class="story">
            <template v-for="(b, i) in event.story" :key="i">
              <div v-if="b.type === 'text'" class="para md" v-html="renderMarkdown(b.text)"></div>
              <figure v-else-if="b.type === 'image' && b !== heroBlock" class="wide">
                <img :src="imageUrl(b.imageId)" :alt="b.caption || event.title" loading="lazy" decoding="async" />
                <figcaption v-if="b.caption">{{ b.caption }}</figcaption>
              </figure>
            </template>
          </div>

          <LicenseList v-if="event.licenses?.length" class="credits" :licenses="event.licenses" />
        </article>

        <p class="bottom"><RouterLink :to="back">Back to timeline</RouterLink></p>
      </main>
    </template>
  </div>
</template>

<style scoped>
.page {
  /* rem, not ch: nav, text and captions use different font sizes but share one column (~65ch of body text) */
  --text: 40rem;
  --wide: 56rem;
  padding: 1.5rem 1.25rem 6rem;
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

.top,
.head,
.story > .para,
.credits,
.bottom {
  max-width: var(--text);
  margin-inline: auto;
}
.top {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 0.25rem 1.5rem;
  font-size: 0.875rem;
}
.context {
  color: var(--muted);
}

.head {
  margin-top: clamp(3rem, 9vw, 5.5rem);
}
.when {
  display: block;
  font-family: var(--serif);
  font-size: clamp(2.25rem, 7vw, 3.5rem);
  line-height: 1.1;
  font-variant-numeric: oldstyle-nums;
  color: var(--accent);
}
.head h1 {
  margin-top: 0.75rem;
  font-size: clamp(1.875rem, 5vw, 2.75rem);
  font-weight: 500;
  letter-spacing: -0.01em;
}
.lede {
  margin-top: 1.25rem;
  font-family: var(--serif);
  font-size: 1.25rem;
  line-height: 1.6;
  color: var(--muted);
  overflow-wrap: anywhere;
}

.story {
  margin-top: 2.5rem;
}
.para {
  font-size: 1.0625rem;
  line-height: 1.75;
  overflow-wrap: anywhere;
}
.para + .para {
  margin-top: 1.25rem;
}

/* images may run wider than the text column, never past the gutters */
.wide {
  max-width: var(--wide);
  margin: 2.75rem auto;
}
.wide img {
  /* portrait images keep their ratio but stay within one screen */
  width: auto;
  max-height: 85vh;
  margin-inline: auto;
  border-radius: var(--radius-sm);
  background: var(--rule);
}
figcaption {
  max-width: var(--text);
  margin: 0.6rem auto 0;
  font-size: 0.875rem;
  color: var(--muted);
}

/* shared elements of the zoom from/to the timeline card (router.ts names the card's counterparts) */
article {
  view-transition-name: story-card;
}
.head .when {
  view-transition-name: story-date;
}
.head h1 {
  view-transition-name: story-title;
}
.hero img {
  view-transition-name: story-image;
}

.bottom {
  margin-top: 4rem;
  padding-top: 1.5rem;
  border-top: 1px solid var(--rule);
}
</style>
