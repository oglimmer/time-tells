<script setup lang="ts">
import { nextTick, ref, useId } from 'vue'
import ImagePicker from './ImagePicker.vue'
import { moveBlock, newKey, type EditBlock } from '../lib/story'

const MAX_BLOCKS = 50 // server limit
const blocks = defineModel<EditBlock[]>({ required: true })
const uid = useId()
const root = ref<HTMLElement | null>(null)
const pickers = ref<Record<number, InstanceType<typeof ImagePicker> | null>>({})

const blockEl = (key: number) => root.value?.querySelector<HTMLElement>(`[data-block="${key}"]`)

async function add(type: 'text' | 'image') {
  const key = newKey()
  blocks.value.push(type === 'text' ? { key, type, text: '' } : { key, type, imageId: null, caption: '' })
  await nextTick()
  if (type === 'text') blockEl(key)?.querySelector('textarea')?.focus()
  else pickers.value[key]?.focus()
}

async function move(i: number, delta: number) {
  const key = blocks.value[i].key
  if (!moveBlock(blocks.value, i, delta)) return
  await nextTick()
  // Moving the DOM node drops focus; put it back on the same button, or its sibling once that one is disabled.
  const el = blockEl(key)
  const same = el?.querySelector<HTMLButtonElement>(delta < 0 ? '[data-act=up]' : '[data-act=down]')
  ;(same && !same.disabled ? same : el?.querySelector<HTMLButtonElement>(delta < 0 ? '[data-act=down]' : '[data-act=up]'))?.focus()
}

async function remove(i: number) {
  blocks.value.splice(i, 1)
  await nextTick()
  const next = blocks.value[i] ?? blocks.value[i - 1]
  if (next) blockEl(next.key)?.querySelector<HTMLButtonElement>('[data-act=remove]')?.focus()
  else root.value?.querySelector<HTMLButtonElement>('[data-act=add-text]')?.focus()
}
</script>

<template>
  <section ref="root" class="story" :aria-labelledby="`${uid}-h`">
    <div class="story-head">
      <h3 :id="`${uid}-h`" class="label">Full story <span class="optional">(optional)</span></h3>
      <p class="hint">Shown on its own page. Readers open it with “Read the full story”. Markdown works in text blocks: <code>**bold**</code>, <code>*italic*</code>, <code>[link](https://…)</code>, lists.</p>
    </div>

    <ol v-if="blocks.length" class="blocks">
      <li
        v-for="(b, i) in blocks"
        :key="b.key"
        :data-block="b.key"
        class="block"
        role="group"
        :aria-label="`${b.type === 'text' ? 'Text' : 'Image'} block ${i + 1} of ${blocks.length}`"
      >
        <div class="block-bar">
          <span class="block-kind" aria-hidden="true">{{ b.type === 'text' ? 'Text' : 'Image' }}</span>
          <div class="block-tools">
            <button
              type="button"
              class="icon-btn"
              data-act="up"
              aria-label="Move up"
              title="Move up"
              :disabled="i === 0"
              @click="move(i, -1)"
            >
              <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M5 12.5 10 7.5l5 5" /></svg>
            </button>
            <button
              type="button"
              class="icon-btn"
              data-act="down"
              aria-label="Move down"
              title="Move down"
              :disabled="i === blocks.length - 1"
              @click="move(i, 1)"
            >
              <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M5 7.5 10 12.5l5-5" /></svg>
            </button>
            <button
              type="button"
              class="icon-btn icon-danger"
              data-act="remove"
              aria-label="Remove"
              title="Remove"
              :disabled="b.busy"
              @click="remove(i)"
            >
              <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M6 6l8 8M14 6l-8 8" /></svg>
            </button>
          </div>
        </div>

        <div v-if="b.type === 'text'" class="field">
          <label :for="`${uid}-t${b.key}`" class="visually-hidden">Text</label>
          <textarea :id="`${uid}-t${b.key}`" v-model="b.text" rows="6" maxlength="20000"></textarea>
        </div>
        <template v-else>
          <ImagePicker
            :ref="(c) => (pickers[b.key] = c as InstanceType<typeof ImagePicker> | null)"
            v-model="b.imageId"
            v-model:busy="b.busy"
            :alt="b.caption || 'story image'"
            hide-label
          />
          <div class="field">
            <label :for="`${uid}-c${b.key}`">Caption <span class="optional">(optional)</span></label>
            <input :id="`${uid}-c${b.key}`" v-model="b.caption" type="text" maxlength="300" />
          </div>
        </template>
      </li>
    </ol>

    <div class="adds">
      <button type="button" class="btn" data-act="add-text" :disabled="blocks.length >= MAX_BLOCKS" @click="add('text')">
        Add text
      </button>
      <button type="button" class="btn" :disabled="blocks.length >= MAX_BLOCKS" @click="add('image')">Add image</button>
    </div>
  </section>
</template>

<style scoped>
.story {
  display: grid;
  gap: 0.875rem;
  padding-top: 1rem;
  border-top: 1px solid var(--rule);
}
.story-head {
  display: grid;
  gap: 0.2rem;
}
.story-head .label {
  font-family: var(--sans);
  font-size: 0.875rem;
  font-weight: 600;
}
.optional {
  font-weight: 400;
  color: var(--muted);
}
.hint {
  font-size: 0.8125rem;
  color: var(--muted);
}
.blocks {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 0.75rem;
}
.block {
  display: grid;
  gap: 0.75rem;
  padding: 0.625rem 0.75rem 0.875rem;
  background: var(--paper);
  border: 1px solid var(--rule);
  border-radius: var(--radius);
}
.block-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-bottom: -0.25rem;
}
.block-kind {
  font-size: 0.8125rem;
  font-weight: 600;
  color: var(--muted);
}
.block-tools {
  display: flex;
  gap: 0.125rem;
}
.icon-btn {
  display: inline-grid;
  place-items: center;
  width: 2rem;
  height: 2rem;
  padding: 0;
  color: var(--muted);
  background: none;
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  cursor: pointer;
}
.icon-btn:hover:not(:disabled) {
  color: var(--ink);
  border-color: var(--rule);
  background: var(--surface);
}
.icon-danger:hover:not(:disabled) {
  color: var(--danger);
  border-color: var(--danger);
}
.icon-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}
.icon-btn svg {
  width: 1.125rem;
  height: 1.125rem;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.75;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.block textarea {
  field-sizing: content; /* grows with the text where supported; rows=6 elsewhere */
  min-height: 9rem;
  max-height: 70vh;
}
.adds {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
}
</style>
