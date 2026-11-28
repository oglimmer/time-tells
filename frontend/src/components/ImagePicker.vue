<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { api, errMsg, imageUrl } from '../api'

const props = withDefaults(defineProps<{ label?: string; alt?: string; hideLabel?: boolean }>(), { label: 'Image', alt: 'image' })
const imageId = defineModel<string | null>({ required: true })
const busy = defineModel<boolean>('busy', { default: false })

const uid = useId()
const imageError = ref('')
const busyText = ref('')
const uploading = computed(() => busyText.value !== '')
watch(uploading, (v) => (busy.value = v))
const fileInput = ref<HTMLInputElement | null>(null)
const browseBtn = ref<HTMLButtonElement | null>(null)
const replaceBtn = ref<HTMLButtonElement | null>(null)
const sourceUrl = ref('')

// All three sources (file, paste, URL) end here: one stored image id.
async function setImage(job: () => Promise<{ id: string }>, msg: string, fallback: string) {
  imageError.value = ''
  busyText.value = msg
  try {
    imageId.value = (await job()).id
    return true
  } catch (err) {
    imageError.value = errMsg(err, fallback)
    return false
  } finally {
    busyText.value = ''
  }
}

const upload = (file: File) => setImage(() => api.uploadImage(file), 'Uploading…', 'The image could not be uploaded.')

async function onFile(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  await upload(file)
  input.value = ''
}

async function fetchUrl() {
  const url = sourceUrl.value.trim()
  if (!url || uploading.value) return
  if (await setImage(() => api.imageFromUrl(url), 'Fetching image…', 'The image could not be fetched.')) sourceUrl.value = ''
}

// Drag and drop on the image card: only file drags are accepted, so text drops keep their default.
const dragOver = ref(false)
const hasFiles = (e: DragEvent) => !!e.dataTransfer?.types.includes('Files')

function onDragOver(e: DragEvent) {
  if (!hasFiles(e) || uploading.value) return
  e.preventDefault()
  dragOver.value = true
}

function onDragLeave(e: DragEvent) {
  if (!(e.currentTarget as Node).contains(e.relatedTarget as Node | null)) dragOver.value = false
}

function onDrop(e: DragEvent) {
  dragOver.value = false
  const file = e.dataTransfer?.files[0]
  if (!file) return
  e.preventDefault()
  if (!uploading.value) void upload(file)
}

// Called for pastes inside this picker, and by the form for pastes that belong to no picker.
function onPaste(e: ClipboardEvent) {
  const dt = e.clipboardData
  if (!dt || uploading.value) return
  const file =
    [...dt.files].find((f) => f.type.startsWith('image/')) ??
    [...dt.items].find((i) => i.kind === 'file' && i.type.startsWith('image/'))?.getAsFile()
  if (file) {
    e.preventDefault()
    void upload(file)
    return
  }
  // A pasted image link counts too, unless the user is typing into a field.
  if ((e.target as HTMLElement).closest('input, textarea, select, [contenteditable]')) return
  const text = dt.getData('text/plain').trim()
  if (/^https?:\/\/\S+$/i.test(text)) {
    e.preventDefault()
    sourceUrl.value = text
    void fetchUrl()
  }
}

const focus = () => (replaceBtn.value ?? browseBtn.value)?.focus()
defineExpose({ onPaste, focus })
</script>

<template>
  <!-- tabindex=-1: clicking empty picker space focuses it, so Ctrl/Cmd+V lands in this picker -->
  <div class="field image-picker" tabindex="-1" data-image-picker @paste="onPaste">
    <span class="label" :class="{ 'visually-hidden': hideLabel }" :id="`${uid}-img`"
      >{{ props.label }} <span v-if="!hideLabel" class="optional">(optional)</span></span
    >
    <div
      class="picker"
      :class="{ 'is-over': dragOver, 'is-busy': uploading, 'has-image': imageId }"
      role="group"
      :aria-label="`${props.label}: drop a file here, paste it, browse, or fetch from a URL`"
      :aria-busy="uploading"
      @dragenter="onDragOver"
      @dragover="onDragOver"
      @dragleave="onDragLeave"
      @drop="onDrop"
    >
      <div v-if="imageId" class="preview">
        <img :src="imageUrl(imageId)" :alt="`Preview: ${props.alt}`" />
        <div class="preview-actions">
          <button ref="replaceBtn" type="button" class="btn btn-sm" :disabled="uploading" @click="fileInput?.click()">
            Replace
          </button>
          <button type="button" class="btn btn-sm btn-danger" :disabled="uploading" @click="imageId = null">
            Remove
          </button>
        </div>
      </div>
      <div v-else class="drop">
        <svg class="drop-icon" viewBox="0 0 24 24" aria-hidden="true">
          <rect x="3" y="4" width="18" height="16" rx="2.5" />
          <circle cx="9" cy="9.5" r="1.75" />
          <path d="m3.5 17.5 5-5 3.5 3.5 2.5-2.5 6 6" />
        </svg>
        <p class="drop-main">
          Drop an image, paste it, or
          <button ref="browseBtn" type="button" class="browse" :disabled="uploading" @click="fileInput?.click()">
            browse
          </button>
        </p>
        <p class="drop-sub">PNG, JPEG, WebP or GIF, up to 10 MB</p>
      </div>

      <div class="url-row">
        <label :for="`${uid}-url`" class="visually-hidden">Image URL</label>
        <input
          :id="`${uid}-url`"
          v-model="sourceUrl"
          type="text"
          inputmode="url"
          autocomplete="off"
          spellcheck="false"
          placeholder="…or paste an image URL"
          :disabled="uploading"
          @keydown.enter.prevent="fetchUrl"
        />
        <button type="button" class="btn btn-sm" :disabled="uploading || !sourceUrl.trim()" @click="fetchUrl">
          Fetch
        </button>
      </div>

      <div class="busy" aria-live="polite">
        <span v-if="uploading" class="spinner" aria-hidden="true"></span>{{ busyText }}
      </div>
    </div>
    <input
      ref="fileInput"
      class="visually-hidden"
      tabindex="-1"
      :aria-labelledby="`${uid}-img`"
      type="file"
      accept="image/png,image/jpeg,image/webp,image/gif"
      :disabled="uploading"
      @change="onFile"
    />
    <p v-if="imageError" class="error" role="alert">{{ imageError }}</p>
  </div>
</template>

<style scoped>
.image-picker:focus {
  outline: none;
  box-shadow: none;
}
.optional {
  font-weight: 400;
  color: var(--muted);
}

/* Image picker: one card for drop, paste, browse and URL. */
.picker {
  position: relative;
  display: grid;
  gap: 0.875rem;
  padding: 1.25rem;
  background: var(--paper);
  border: 1.5px dashed color-mix(in srgb, var(--rule) 55%, var(--muted));
  border-radius: var(--radius);
  transition:
    border-color 0.15s,
    background-color 0.15s;
}
.picker:hover {
  border-color: var(--muted);
}
.picker.is-over {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.picker.has-image {
  padding: 0.5rem;
  border-style: solid;
}
.picker.has-image .url-row {
  margin: 0 0.25rem 0.25rem;
}

.drop {
  display: grid;
  justify-items: center;
  gap: 0.25rem;
  padding-block: 0.75rem 0.25rem;
  text-align: center;
}
.drop-icon {
  width: 2.25rem;
  height: 2.25rem;
  margin-bottom: 0.25rem;
  fill: none;
  stroke: var(--accent);
  stroke-width: 1.5;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.drop-main {
  font-size: 0.9375rem;
}
.drop-sub {
  font-size: 0.8125rem;
  color: var(--muted);
}
.browse {
  font: inherit;
  font-weight: 600;
  color: var(--accent);
  background: none;
  border: 0;
  padding: 0 0.1em;
  cursor: pointer;
  text-decoration: underline;
  text-underline-offset: 0.18em;
}
.browse:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.preview {
  position: relative;
}
.preview img {
  width: 100%;
  min-height: 6rem;
  max-height: 16rem;
  object-fit: cover;
  background: var(--surface);
  border-radius: calc(var(--radius) - 4px);
}
.preview-actions {
  position: absolute;
  top: 0.5rem;
  right: 0.5rem;
  display: flex;
  gap: 0.25rem;
  padding: 0.25rem;
  background: color-mix(in srgb, var(--surface) 82%, transparent);
  backdrop-filter: blur(6px);
  border-radius: calc(var(--radius-sm) + 0.25rem);
  box-shadow: var(--shadow);
}
.btn-sm {
  font-size: 0.8125rem;
  padding: 0.4em 0.75em;
}

/* URL input + Fetch read as one joined pill. */
.url-row {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  width: 100%;
  max-width: 28rem;
  justify-self: center;
  padding: 0.2rem 0.2rem 0.2rem 0.35rem;
  background: var(--surface);
  border: 1px solid var(--rule);
  border-radius: 999px;
}
.picker.has-image .url-row {
  max-width: none;
}
.url-row:hover {
  border-color: var(--muted);
}
.url-row:has(input:focus-visible) {
  border-color: var(--accent);
  box-shadow: var(--focus);
}
.url-row input {
  flex: 1;
  min-width: 0;
  border: 0;
  background: transparent;
  padding: 0.35em 0.6em;
}
.url-row input:focus-visible {
  box-shadow: none;
}
.url-row .btn {
  border-radius: 999px;
}
.url-row .btn:focus-visible {
  border-radius: 999px;
}

.busy {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 0.6rem;
  font-size: 0.9375rem;
  font-weight: 500;
  color: var(--ink);
  background: color-mix(in srgb, var(--paper) 88%, transparent);
  border-radius: inherit;
  opacity: 0;
  pointer-events: none;
}
.picker.is-busy .busy {
  opacity: 1;
  pointer-events: auto;
}
.spinner {
  width: 1.1rem;
  height: 1.1rem;
  border: 2px solid var(--rule);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
@media (prefers-reduced-motion: reduce) {
  .spinner {
    animation: none;
  }
  .picker {
    transition: none;
  }
}
</style>
