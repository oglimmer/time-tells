import { ref } from 'vue'
import type { Timeline, TimelineDetail } from '../types'

export const LANG_PATTERN = '[a-z]{2,3}(-[a-z0-9]{2,8})?' // same as the server

// first wanted language in have: same tag, then same base language
function match(have: string[], wanted: readonly string[]): string | undefined {
  for (const w of wanted.map((l) => l.toLowerCase())) {
    const hit = have.find((l) => l === w) ?? have.find((l) => l.split('-')[0] === w.split('-')[0])
    if (hit) return hit
  }
}

const langsOf = (t: Timeline) => [t.lang, ...Object.keys(t.translations)]

/** The reader's pick for all timelines, then the browser languages. */
const wanted = (): string[] => [...(chosen.value[ALL] ? [chosen.value[ALL]] : []), ...(navigator.languages ?? [])]

/** The first wanted language the timeline has, else its default. */
export function pickLang(t: Timeline, want: readonly string[] = wanted()): string {
  return match(langsOf(t), want) ?? t.defaultLang
}

// The reader's explicit pick per timeline id; per-browser convenience, so storage may fail or be empty.
const KEY = 'tt-lang'
export const ALL = '*' // key of the pick made for all timelines on the home page; ids are uuids, so no clash
function loadChosen(): Record<string, string> {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? '{}') ?? {}
  } catch {
    return {}
  }
}
const chosen = ref(loadChosen())

/** Pick for one timeline, or with ALL for every timeline (this drops the single picks). */
export function chooseLang(timelineId: string, lang: string) {
  chosen.value = timelineId === ALL ? { [ALL]: lang } : { ...chosen.value, [timelineId]: lang }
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

/** Every language of these timelines, the main language of each first. */
export const allLangs = (ts: Timeline[]) => [...new Set(ts.flatMap(langsOf))]

/** The language the home page shows most: the pick for all, else the first browser match. */
export function commonLang(ts: Timeline[]): string {
  const have = allLangs(ts)
  return match(have, wanted()) ?? have[0] ?? ''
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
