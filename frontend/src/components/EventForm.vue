<script setup lang="ts">
import { computed, reactive, ref, useId } from 'vue'
import { api, errMsg } from '../api'
import type { EventInput, License, TimelineEvent } from '../types'
import { cleanStory, toEditBlocks } from '../lib/story'
import { langName } from '../lib/lang'
import ImagePicker from './ImagePicker.vue'
import StoryEditor from './StoryEditor.vue'

const props = defineProps<{ timelineId: string; event?: TimelineEvent; langs: string[] }>()
const emit = defineEmits<{ saved: [ev: TimelineEvent]; cancel: [] }>()

const uid = useId()
const form = reactive<Omit<EventInput, 'story' | 'licenses' | 'translations'>>({
  title: props.event?.title ?? '',
  eventDate: props.event?.eventDate ?? '',
  datePrecision: props.event?.datePrecision ?? 'day',
  body: props.event?.body ?? '',
  imageId: props.event?.imageId ?? null,
})
const story = ref(toEditBlocks(props.event?.story))
// one entry per timeline translation; empty ones are not saved
const translations = ref(
  props.langs.map((lang) => {
    const t = props.event?.translations[lang]
    return { lang, title: t?.title ?? '', body: t?.body ?? '', imageId: t?.imageId ?? null, busy: false, story: toEditBlocks(t?.story) }
  }),
)
const licenses = ref<License[]>((props.event?.licenses ?? []).map((l) => ({ ...l })))
const MAX_LICENSES = 20 // server limit
const error = ref('')
const saving = ref(false)
const imageBusy = ref(false)
const uploading = computed(
  () => imageBusy.value || translations.value.some((t) => t.busy) || [story.value, ...translations.value.map((t) => t.story)].some((s) => s.some((b) => b.busy)),
)
const summaryPicker = ref<InstanceType<typeof ImagePicker> | null>(null)

// Pickers handle pastes inside themselves; a paste elsewhere outside a text field goes to the summary image.
function onPaste(e: ClipboardEvent) {
  const t = e.target as HTMLElement
  if (t.closest('[data-image-picker], input, textarea, select, [contenteditable]')) return
  summaryPicker.value?.onPaste(e)
}

async function submit() {
  error.value = ''
  saving.value = true
  const body: EventInput = {
    ...form,
    title: form.title.trim(),
    story: cleanStory(story.value),
    licenses: licenses.value,
    translations: Object.fromEntries(
      translations.value.map((t) => [t.lang, { title: t.title.trim(), body: t.body, imageId: t.imageId, story: cleanStory(t.story) }]),
    ),
  }
  try {
    const ev = props.event
      ? await api.updateEvent(props.event.id, body)
      : await api.createEvent(props.timelineId, body)
    emit('saved', ev)
  } catch (e) {
    error.value = errMsg(e, 'The event could not be saved.')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <!-- tabindex=-1: clicking empty form space focuses the form, so Ctrl/Cmd+V reaches @paste -->
  <form class="event-form" tabindex="-1" @submit.prevent="submit" @keydown.esc="emit('cancel')" @paste="onPaste">
    <div class="field">
      <label :for="`${uid}-title`">Title</label>
      <input :id="`${uid}-title`" v-model="form.title" type="text" required maxlength="200" />
    </div>

    <div class="row">
      <div class="field">
        <label :for="`${uid}-date`">Date</label>
        <input :id="`${uid}-date`" v-model="form.eventDate" type="date" required />
      </div>
      <div class="field">
        <label :for="`${uid}-prec`">Show date as</label>
        <select :id="`${uid}-prec`" v-model="form.datePrecision">
          <option value="year">Year only</option>
          <option value="month">Month and year</option>
          <option value="day">Full date</option>
        </select>
      </div>
    </div>

    <div class="field">
      <label :for="`${uid}-body`">Summary</label>
      <textarea :id="`${uid}-body`" v-model="form.body" rows="5" :aria-describedby="`${uid}-body-hint`"></textarea>
      <p :id="`${uid}-body-hint`" class="hint">Shown on the timeline. Keep it to a few sentences. Markdown works: <code>**bold**</code>, <code>*italic*</code>, <code>[link](https://…)</code>, lists.</p>
    </div>

    <ImagePicker ref="summaryPicker" v-model="form.imageId" v-model:busy="imageBusy" :alt="form.title || 'event image'" />

    <StoryEditor v-model="story" />

    <details v-for="t in translations" :key="t.lang" class="translation" :open="!!(t.title || t.body || t.imageId || t.story.length)">
      <summary>Translation: {{ langName(t.lang) }}</summary>
      <p class="hint">Empty fields show the main text and image. The story here has its own text and image blocks.</p>
      <div class="field">
        <label :for="`${uid}-title-${t.lang}`">Title</label>
        <input :id="`${uid}-title-${t.lang}`" v-model="t.title" type="text" maxlength="200" :lang="t.lang" />
      </div>
      <div class="field">
        <label :for="`${uid}-body-${t.lang}`">Summary</label>
        <textarea :id="`${uid}-body-${t.lang}`" v-model="t.body" rows="4" :lang="t.lang"></textarea>
      </div>
      <p class="hint">Image for this language, only when the main image has text in it:</p>
      <ImagePicker v-model="t.imageId" v-model:busy="t.busy" :alt="t.title || form.title || 'event image'" />
      <StoryEditor v-model="t.story" />
    </details>

    <fieldset class="licenses">
      <legend>Licenses <span class="optional">(optional)</span></legend>
      <p class="hint">Credit the sources of the text and images. Text and URL are both optional. Empty rows are not saved.</p>
      <div v-for="(l, i) in licenses" :key="i" class="license" role="group" :aria-label="`License ${i + 1}`">
        <div class="field">
          <label :for="`${uid}-lt${i}`">Covers</label>
          <select :id="`${uid}-lt${i}`" v-model="l.type">
            <option value="text">Text</option>
            <option value="image">Image</option>
          </select>
        </div>
        <div class="field">
          <label :for="`${uid}-lx${i}`">Text</label>
          <input :id="`${uid}-lx${i}`" v-model="l.text" type="text" maxlength="300" placeholder="CC BY-SA 4.0, Jane Doe" />
        </div>
        <div class="field">
          <label :for="`${uid}-lu${i}`">URL</label>
          <input :id="`${uid}-lu${i}`" v-model="l.url" type="url" maxlength="2000" placeholder="https://…" />
        </div>
        <button type="button" class="btn" @click="licenses.splice(i, 1)">Remove</button>
      </div>
      <div>
        <button
          type="button"
          class="btn"
          :disabled="licenses.length >= MAX_LICENSES"
          @click="licenses.push({ type: 'image', text: '', url: '' })"
        >
          Add license
        </button>
      </div>
    </fieldset>

    <p v-if="error" class="error" role="alert">{{ error }}</p>

    <div class="buttons">
      <button type="submit" class="btn btn-primary" :disabled="saving || uploading">
        {{ saving ? 'Saving…' : event ? 'Save event' : 'Add event' }}
      </button>
      <button type="button" class="btn" @click="emit('cancel')">Cancel</button>
    </div>
  </form>
</template>

<style scoped>
.event-form {
  display: grid;
  gap: 1rem;
  padding: 1.25rem;
  background: var(--surface);
  border: 1px solid var(--accent);
  border-radius: var(--radius);
}
.row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
  gap: 1rem;
}
.translation {
  display: grid;
  gap: 0.75rem;
  padding: 1rem 0 0;
  border-top: 1px solid var(--rule);
}
.translation summary {
  font-size: 0.875rem;
  font-weight: 600;
  cursor: pointer;
}
.translation > .hint {
  font-size: 0.8125rem;
  color: var(--muted);
}
.licenses {
  display: grid;
  gap: 0.75rem;
  margin: 0;
  padding: 1rem 0 0;
  border: 0;
  border-top: 1px solid var(--rule);
}
.licenses legend {
  padding: 0;
  font-size: 0.875rem;
  font-weight: 600;
}
.licenses .hint {
  font-size: 0.8125rem;
  color: var(--muted);
}
.optional {
  font-weight: 400;
  color: var(--muted);
}
.license {
  display: grid;
  grid-template-columns: 8rem 1fr 1fr auto;
  align-items: end;
  gap: 0.5rem;
}
@media (max-width: 40rem) {
  .license {
    grid-template-columns: 1fr;
  }
}
.event-form:focus {
  outline: none;
}
.buttons {
  display: flex;
  gap: 0.5rem;
}
</style>
