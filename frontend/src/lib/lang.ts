import { ref } from 'vue'
import type { Timeline, TimelineDetail } from '../types'

export const LANG_PATTERN = '[a-z]{2,3}(-[a-z0-9]{2,8})?' // same as the server

/** The first browser language the timeline has (same tag, then same base language), else its default. */
export function pickLang(t: Timeline, wanted: readonly string[] = navigator.languages ?? []): string {
  const have = [t.lang, ...Object.keys(t.translations)]
  for (const w of wanted.map((l) => l.toLowerCase())) {
    const hit = have.find((l) => l === w) ?? have.find((l) => l.split('-')[0] === w.split('-')[0])
    if (hit) return hit
  }
  return t.defaultLang
}

// The reader's explicit pick per timeline id; per-browser convenience, so storage may fail or be empty.
const KEY = 'tt-lang'
function loadChosen(): Record<string, string> {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? '{}') ?? {}
  } catch {
    return {}
  }
}
const chosen = ref(loadChosen())

export function chooseLang(timelineId: string, lang: string) {
  chosen.value = { ...chosen.value, [timelineId]: lang }
  try {
    localStorage.setItem(KEY, JSON.stringify(chosen.value))
  } catch {
    /* not saved: the choice lasts until reload */
  }
}

/** The reader's pick when the timeline still has it, else the browser match or the default. */
export function shownLang(t: Timeline): string {
  const c = chosen.value[t.id]
  return c && (c === t.lang || c in t.translations) ? c : pickLang(t)
}

/** The timeline's texts in lang; lang is then the shown language. */
export function localizeTimeline<T extends Timeline>(t: T, lang = shownLang(t)): T {
  const tr = lang === t.lang ? undefined : t.translations[lang]
  return tr ? { ...t, lang, title: tr.title || t.title, description: tr.description || t.description } : t
}

export function localize(t: TimelineDetail, lang = shownLang(t)): TimelineDetail {
  if (lang === t.lang) return t
  return {
    ...localizeTimeline(t, lang),
    events: t.events.map((e) => {
      const tr = e.translations[lang]
      return tr ? { ...e, title: tr.title || e.title, body: tr.body || e.body, imageId: tr.imageId || e.imageId, story: tr.story.length ? tr.story : e.story } : e
    }),
  }
}

/** A language's name in itself: Deutsch, Français. */
export function nativeName(code: string): string {
  try {
    const name = new Intl.DisplayNames([code], { type: 'language' }).of(code)
    return name ? name.charAt(0).toLocaleUpperCase(code) + name.slice(1) : code
  } catch {
    return code
  }
}

/** "Deutsch (de)" style label in the viewer's own language. */
export function langName(code: string): string {
  try {
    const name = new Intl.DisplayNames([navigator.language], { type: 'language' }).of(code)
    return name && name !== code ? `${name} (${code})` : code
  } catch {
    return code
  }
}
