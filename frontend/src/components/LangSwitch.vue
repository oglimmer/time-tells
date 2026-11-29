<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'
import { ALL, allLangs, chooseLang, commonLang, nativeName, shownLang } from '../lib/lang'
import type { Timeline } from '../types'

// raw timelines (not localized), so lang is still each main language; one = pick for it, more = pick for all
const props = defineProps<{ timelines: Timeline[] }>()
const one = computed(() => (props.timelines.length === 1 ? props.timelines[0] : null))
const langs = computed(() => allLangs(props.timelines))
const current = computed(() => (one.value ? shownLang(one.value) : commonLang(props.timelines)))
const open = ref(false)
const root = ref<HTMLElement | null>(null)
const id = useId()

function onDoc(e: Event) {
  if (!root.value?.contains(e.target as Node)) open.value = false
}
watch(open, async (o) => {
  if (o) {
    document.addEventListener('pointerdown', onDoc)
    await nextTick()
    root.value?.querySelector<HTMLButtonElement>('[aria-current="true"]')?.focus()
  } else document.removeEventListener('pointerdown', onDoc)
})
onBeforeUnmount(() => document.removeEventListener('pointerdown', onDoc))

// only when focus moves to another element: Safari clicks leave relatedTarget null, the pointerdown check handles those
function onFocusOut(e: FocusEvent) {
  const to = e.relatedTarget as Node | null
  if (to && !root.value?.contains(to)) open.value = false
}

function close() {
  open.value = false
  root.value?.querySelector<HTMLButtonElement>('.toggle')?.focus()
}

function pick(l: string) {
  chooseLang(one.value?.id ?? ALL, l)
  close()
}
</script>

<template>
  <div v-if="langs.length > 1" ref="root" class="lang-switch" @keydown.esc="close" @focusout="onFocusOut">
    <button
      type="button"
      class="toggle"
      :aria-expanded="open"
      :aria-controls="id"
      :aria-label="`Language: ${nativeName(current)}`"
      @click="open = !open"
    >
      <span aria-hidden="true">文A</span>
    </button>
    <ul v-if="open" :id="id" class="menu">
      <li v-for="l in langs" :key="l">
        <button type="button" :lang="l" :aria-current="l === current" @click="pick(l)">
          <span class="check" aria-hidden="true">{{ l === current ? '✓' : '' }}</span>{{ nativeName(l) }}
        </button>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.lang-switch {
  position: relative;
}
.toggle {
  font: inherit;
  font-size: 0.875rem;
  line-height: 1;
  padding: 0.35rem 0.5rem;
  color: var(--muted);
  background: none;
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  cursor: pointer;
}
.toggle:hover,
.toggle[aria-expanded='true'] {
  color: inherit;
  border-color: var(--rule);
}
.menu {
  position: absolute;
  right: 0;
  top: calc(100% + 0.25rem);
  z-index: 10;
  min-width: 10rem;
  margin: 0;
  padding: 0.25rem;
  list-style: none;
  background: var(--surface);
  border: 1px solid var(--rule);
  border-radius: var(--radius-sm);
  box-shadow: 0 4px 16px rgb(0 0 0 / 0.12);
}
.menu button {
  display: flex;
  width: 100%;
  gap: 0.4rem;
  padding: 0.4rem 0.6rem;
  font: inherit;
  text-align: left;
  color: inherit;
  background: none;
  border: 0;
  border-radius: var(--radius-sm);
  cursor: pointer;
}
.menu button:hover,
.menu button:focus-visible {
  background: var(--rule);
}
.menu button[aria-current='true'] {
  font-weight: 600;
}
.check {
  width: 1em;
  color: var(--accent);
}
</style>
