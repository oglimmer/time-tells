<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api, errMsg, errStatus } from '../api'
import EventForm from '../components/EventForm.vue'
import { formatEventDate, suggestSlug } from '../lib/format'
import { LANG_PATTERN, langName } from '../lib/lang'
import type { Timeline, TimelineDetail, TimelineEvent, TimelineText } from '../types'

const props = defineProps<{ id?: string }>()
const router = useRouter()

const timeline = ref<TimelineDetail | null>(null)
const blank = () => ({ title: '', description: '', slug: '', public: true, lang: 'en', defaultLang: 'en', translations: {} as Record<string, TimelineText> })
const form = reactive(blank())
const newLang = ref('')
const langError = ref('')
const slugTouched = ref(false)
const loadError = ref('')
const notFound = ref(false)
const saveError = ref('')
const saved = ref(false)
const saving = ref(false)

const events = ref<TimelineEvent[]>([])
const editing = ref<string | 'new' | null>(null)
const confirmId = ref<string | null>(null)
const eventError = ref('')

const isNew = computed(() => !props.id)

watch(
  () => props.id,
  async (id) => {
    timeline.value = null
    loadError.value = ''
    notFound.value = false
    editing.value = null
    if (!id) {
      Object.assign(form, blank())
      slugTouched.value = false
      return
    }
    try {
      const t = await api.timeline(id)
      timeline.value = t
      events.value = t.events
      setForm(t)
    } catch (e) {
      if (errStatus(e) === 404) notFound.value = true
      else loadError.value = errMsg(e, 'This timeline could not be loaded.')
    }
  },
  { immediate: true },
)

watch(
  () => form.title,
  (title) => {
    if (isNew.value && !slugTouched.value) form.slug = suggestSlug(title)
  },
)

// copies, so editing the form never changes the saved timeline
function setForm(t: Timeline) {
  const translations = Object.fromEntries(Object.entries(t.translations).map(([l, x]) => [l, { ...x }]))
  Object.assign(form, { title: t.title, description: t.description, slug: t.slug, public: t.public, lang: t.lang, defaultLang: t.defaultLang, translations })
}

// the default follows the main language unless the creator picked a translation
function setLang(l: string) {
  if (form.defaultLang === form.lang) form.defaultLang = l
  form.lang = l
}

function addLang() {
  const l = newLang.value.trim().toLowerCase()
  langError.value = ''
  if (!new RegExp(`^${LANG_PATTERN}$`).test(l)) langError.value = 'Use a language code like de, fr or pt-br.'
  else if (l === form.lang || form.translations[l]) langError.value = `${langName(l)} is already there.`
  else {
    form.translations[l] = { title: '', description: '' }
    newLang.value = ''
  }
}

function removeLang(l: string) {
  delete form.translations[l]
  if (form.defaultLang === l) form.defaultLang = form.lang
}

async function saveTimeline() {
  saveError.value = ''
  saved.value = false
  saving.value = true
  const body = { ...form, title: form.title.trim(), description: form.description.trim(), slug: form.slug.trim() }
  try {
    if (props.id) {
      const t = await api.updateTimeline(props.id, body)
      timeline.value = { ...timeline.value!, ...t }
      setForm(t)
      saved.value = true
    } else {
      const t = await api.createTimeline({ ...body, slug: body.slug || undefined })
      await router.replace(`/create/timelines/${t.id}`)
    }
  } catch (e) {
    saveError.value =
      errStatus(e) === 409
        ? `The address "/t/${body.slug}" is already used by another timeline. Choose a different slug.`
        : errMsg(e, 'The timeline could not be saved.')
  } finally {
    saving.value = false
  }
}

const byDate = (a: TimelineEvent, b: TimelineEvent) => a.eventDate.localeCompare(b.eventDate)

function onSaved(ev: TimelineEvent) {
  events.value = [...events.value.filter((x) => x.id !== ev.id), ev].sort(byDate)
  editing.value = null
}

async function removeEvent(ev: TimelineEvent) {
  eventError.value = ''
  try {
    await api.deleteEvent(ev.id)
    events.value = events.value.filter((x) => x.id !== ev.id)
    confirmId.value = null
  } catch (e) {
    eventError.value = errMsg(e, `"${ev.title}" could not be deleted.`)
  }
}
</script>

<template>
  <RouterLink to="/create" class="back">All timelines</RouterLink>

  <div v-if="notFound" class="state">
    <h1>Timeline not found</h1>
    <p>It may have been deleted.</p>
  </div>
  <p v-else-if="loadError" class="error" role="alert">{{ loadError }}</p>
  <p v-else-if="id && !timeline" class="muted" aria-live="polite">Loading…</p>

  <template v-else>
    <div class="head">
      <h1>{{ isNew ? 'New timeline' : form.title || 'Untitled' }}</h1>
      <RouterLink v-if="timeline" :to="`/t/${timeline.slug}`" class="btn">View page</RouterLink>
    </div>

    <form class="panel" @submit.prevent="saveTimeline">
      <div class="field">
        <label for="tl-title">Title</label>
        <input id="tl-title" v-model="form.title" type="text" required maxlength="200" />
      </div>
      <div class="field">
        <label for="tl-desc">Description</label>
        <textarea id="tl-desc" v-model="form.description" rows="3" aria-describedby="tl-desc-hint"></textarea>
        <span id="tl-desc-hint" class="hint">Markdown works: <code>**bold**</code>, <code>*italic*</code>, <code>[link](https://…)</code>, lists.</span>
      </div>
      <div class="field">
        <label for="tl-slug">Slug</label>
        <input
          id="tl-slug"
          v-model="form.slug"
          type="text"
          :required="!isNew"
          pattern="[a-z0-9]+(-[a-z0-9]+)*"
          aria-describedby="tl-slug-hint"
          @input="slugTouched = true"
        />
        <span id="tl-slug-hint" class="hint">
          The public address: /t/{{ form.slug || 'your-slug' }}. Lowercase letters, digits and dashes.
        </span>
      </div>
      <div class="field">
        <label class="check">
          <input v-model="form.public" type="checkbox" aria-describedby="tl-public-hint" />
          Show on the home page
        </label>
        <span id="tl-public-hint" class="hint">When off, only people who know the address can open it.</span>
      </div>
      <div class="row2">
        <div class="field">
          <label for="tl-lang">Language of the texts</label>
          <input id="tl-lang" :value="form.lang" type="text" @input="setLang(($event.target as HTMLInputElement).value)" required :pattern="LANG_PATTERN" maxlength="12" aria-describedby="tl-lang-hint" />
          <span id="tl-lang-hint" class="hint">A language code: en, de, fr, pt-br.</span>
        </div>
        <div class="field">
          <label for="tl-default">Default language</label>
          <select id="tl-default" v-model="form.defaultLang" aria-describedby="tl-default-hint">
            <option :value="form.lang">{{ langName(form.lang) }}</option>
            <option v-for="(_, l) in form.translations" :key="l" :value="l">{{ langName(l) }}</option>
          </select>
          <span id="tl-default-hint" class="hint">Readers see their browser's language if the timeline has it. Otherwise they see this one.</span>
        </div>
      </div>

      <fieldset class="langs">
        <legend>Translations <span class="optional">(optional)</span></legend>
        <p class="hint">Empty fields show the main text. Translate the events in each event's form after you save.</p>
        <div v-for="(tr, l) in form.translations" :key="l" class="lang" role="group" :aria-label="langName(l)">
          <div class="lang-head">
            <strong>{{ langName(l) }}</strong>
            <button type="button" class="btn" @click="removeLang(l)">Remove</button>
          </div>
          <div class="field">
            <label :for="`tl-title-${l}`">Title</label>
            <input :id="`tl-title-${l}`" v-model="tr.title" type="text" maxlength="200" :lang="l" />
          </div>
          <div class="field">
            <label :for="`tl-desc-${l}`">Description</label>
            <textarea :id="`tl-desc-${l}`" v-model="tr.description" rows="3" :lang="l"></textarea>
          </div>
        </div>
        <div class="add-lang">
          <div class="field">
            <label for="tl-new-lang">Language code</label>
            <input id="tl-new-lang" v-model="newLang" type="text" maxlength="12" placeholder="de" @keydown.enter.prevent="addLang" />
          </div>
          <button type="button" class="btn" @click="addLang">Add translation</button>
        </div>
        <p v-if="langError" class="error" role="alert">{{ langError }}</p>
      </fieldset>

      <p v-if="saveError" class="error" role="alert">{{ saveError }}</p>
      <div class="buttons">
        <button type="submit" class="btn btn-primary" :disabled="saving">
          {{ saving ? 'Saving…' : isNew ? 'Create timeline' : 'Save changes' }}
        </button>
        <span v-if="saved" class="ok" role="status">Saved</span>
      </div>
    </form>

    <section v-if="timeline" class="events" aria-labelledby="events-h">
      <div class="head">
        <h2 id="events-h">Events</h2>
        <button v-if="editing !== 'new'" type="button" class="btn btn-primary" @click="editing = 'new'">
          Add event
        </button>
      </div>

      <EventForm v-if="editing === 'new'" :timeline-id="timeline.id" :langs="Object.keys(timeline.translations)" @saved="onSaved" @cancel="editing = null" />

      <p v-if="eventError" class="error" role="alert">{{ eventError }}</p>

      <p v-if="!events.length && editing !== 'new'" class="muted">
        No events yet. Add the first one to start the story.
      </p>

      <ol class="rows">
        <li v-for="ev in events" :key="ev.id">
          <EventForm
            v-if="editing === ev.id"
            :timeline-id="timeline.id"
            :event="ev"
            :langs="Object.keys(timeline.translations)"
            @saved="onSaved"
            @cancel="editing = null"
          />
          <div v-else class="row">
            <time class="date" :datetime="ev.eventDate">{{ formatEventDate(ev.eventDate, ev.datePrecision) }}</time>
            <span class="title">
              {{ ev.title }}
              <span v-if="ev.imageId" class="tag">with image</span>
            </span>
            <div v-if="confirmId === ev.id" class="actions" role="group" :aria-label="`Confirm deleting ${ev.title}`">
              <span class="warn">Delete this event?</span>
              <button type="button" class="btn btn-danger-solid" @click="removeEvent(ev)">Delete</button>
              <button type="button" class="btn" @click="confirmId = null">Cancel</button>
            </div>
            <div v-else class="actions">
              <button type="button" class="btn" @click="editing = ev.id">Edit</button>
              <button type="button" class="btn btn-danger" @click="confirmId = ev.id">Delete</button>
            </div>
          </div>
        </li>
      </ol>
    </section>
  </template>
</template>

<style scoped>
.row2 {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
  gap: 1rem;
}
.langs {
  display: grid;
  gap: 0.75rem;
  margin: 0;
  padding: 1rem 0 0;
  border: 0;
  border-top: 1px solid var(--rule);
}
.langs > .hint {
  font-size: 0.8125rem;
  color: var(--muted);
}
.langs legend {
  padding: 0;
  font-size: 0.875rem;
  font-weight: 600;
}
.optional {
  font-weight: 400;
  color: var(--muted);
}
.lang {
  display: grid;
  gap: 0.5rem;
  padding: 0.75rem;
  border: 1px solid var(--rule);
  border-radius: var(--radius-sm);
}
.lang-head,
.add-lang {
  display: flex;
  align-items: end;
  justify-content: space-between;
  gap: 0.5rem;
}
.add-lang {
  justify-content: start;
}
.field .check {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}
.back {
  font-size: 0.875rem;
  color: var(--muted);
}
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  flex-wrap: wrap;
  margin: 1rem 0 1.25rem;
}
h1 {
  font-size: 2rem;
  overflow-wrap: anywhere;
}
h2 {
  font-size: 1.5rem;
}
.muted,
.state p {
  color: var(--muted);
}
.state {
  margin-top: 2rem;
  display: grid;
  gap: 0.5rem;
}
.panel {
  display: grid;
  gap: 1rem;
  padding: 1.25rem;
  background: var(--surface);
  border: 1px solid var(--rule);
  border-radius: var(--radius);
}
.buttons {
  display: flex;
  align-items: center;
  gap: 0.75rem;
}
.ok {
  color: var(--accent);
  font-size: 0.875rem;
  font-weight: 600;
}
.events {
  margin-top: 3rem;
  display: grid;
  gap: 1rem;
}
.events .head {
  margin: 0;
}
.rows {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 0.5rem;
}
.row {
  display: grid;
  grid-template-columns: 10rem 1fr auto;
  align-items: center;
  gap: 0.5rem 1rem;
  padding: 0.6rem 0.9rem;
  background: var(--surface);
  border: 1px solid var(--rule);
  border-radius: var(--radius-sm);
}
.date {
  font-family: var(--serif);
  color: var(--accent);
  font-variant-numeric: oldstyle-nums;
}
.title {
  min-width: 0;
  overflow-wrap: anywhere;
}
.tag {
  margin-left: 0.4rem;
  font-size: 0.75rem;
  color: var(--muted);
  font-style: italic;
}
.actions {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.warn {
  font-size: 0.875rem;
  color: var(--danger);
}
@media (max-width: 600px) {
  .row {
    grid-template-columns: 1fr;
  }
}
</style>
