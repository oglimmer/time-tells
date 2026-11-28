<script setup lang="ts">
import { computed, reactive, ref, useId } from 'vue'
import { api, errMsg } from '../api'
import type { EventInput, TimelineEvent } from '../types'
import { cleanStory, toEditBlocks } from '../lib/story'
import ImagePicker from './ImagePicker.vue'
import StoryEditor from './StoryEditor.vue'

const props = defineProps<{ timelineId: string; event?: TimelineEvent }>()
const emit = defineEmits<{ saved: [ev: TimelineEvent]; cancel: [] }>()

const uid = useId()
const form = reactive<Omit<EventInput, 'story'>>({
  title: props.event?.title ?? '',
  eventDate: props.event?.eventDate ?? '',
  datePrecision: props.event?.datePrecision ?? 'day',
  body: props.event?.body ?? '',
  imageId: props.event?.imageId ?? null,
})
const story = ref(toEditBlocks(props.event?.story))
const error = ref('')
const saving = ref(false)
const imageBusy = ref(false)
const uploading = computed(() => imageBusy.value || story.value.some((b) => b.busy))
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
  const body: EventInput = { ...form, title: form.title.trim(), story: cleanStory(story.value) }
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
.event-form:focus {
  outline: none;
}
.buttons {
  display: flex;
  gap: 0.5rem;
}
</style>
