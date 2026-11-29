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

/** The timeline's texts in lang; lang is then the shown language. */
export function localizeTimeline<T extends Timeline>(t: T, lang = pickLang(t)): T {
  const tr = lang === t.lang ? undefined : t.translations[lang]
  return tr ? { ...t, lang, title: tr.title || t.title, description: tr.description || t.description } : t
}

export function localize(t: TimelineDetail, lang = pickLang(t)): TimelineDetail {
  if (lang === t.lang) return t
  return {
    ...localizeTimeline(t, lang),
    events: t.events.map((e) => {
      const tr = e.translations[lang]
      return tr ? { ...e, title: tr.title || e.title, body: tr.body || e.body, story: tr.story.length ? tr.story : e.story } : e
    }),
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
