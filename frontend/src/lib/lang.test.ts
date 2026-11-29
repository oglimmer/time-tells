import { describe, expect, it } from 'vitest'
import { ALL, allLangs, chooseLang, commonLang, localize, pickLang, shownLang } from './lang'
import type { TimelineDetail } from '../types'

const t: TimelineDetail = {
  id: '1', slug: 's', title: 'History', description: 'd', public: true, ownerName: '', createdAt: '', updatedAt: '',
  lang: 'en', defaultLang: 'de',
  translations: { de: { title: 'Geschichte', description: '' }, 'pt-br': { title: 'História', description: '' } },
  events: [{
    id: 'e', timelineId: '1', title: 'Start', eventDate: '2000-01-01', datePrecision: 'day', body: 'b', imageId: null,
    story: [], licenses: [], translations: { de: { title: 'Anfang', body: '', story: [], imageId: 'img-de' }, en: { title: 'shadowed', body: '', story: [] } },
  }],
}

describe('pickLang', () => {
  it('takes the first browser language the timeline has', () => {
    expect(pickLang(t, ['fr', 'de-AT', 'en'])).toBe('de')
    expect(pickLang(t, ['pt'])).toBe('pt-br')
    expect(pickLang(t, ['en-US', 'de'])).toBe('en')
  })
  it('falls back to the creator default', () => {
    expect(pickLang(t, ['fr'])).toBe('de')
    expect(pickLang(t, [])).toBe('de')
  })
})

describe('localize', () => {
  it('uses translated texts and falls back to the main text when empty', () => {
    const d = localize(t, 'de')
    expect([d.lang, d.title, d.description, d.events[0].title, d.events[0].body, d.events[0].imageId]).toEqual(['de', 'Geschichte', 'd', 'Anfang', 'b', 'img-de'])
  })
  it('keeps the main texts for the main language', () => {
    expect(localize(t, 'en').events[0].title).toBe('Start')
  })
})

describe('shownLang', () => {
  it('uses the reader pick while the timeline has that language', () => {
    chooseLang('1', 'pt-br')
    expect(shownLang(t)).toBe('pt-br')
    chooseLang('1', 'fr') // no such translation (any more): back to the browser match or default
    expect(shownLang(t)).toBe(pickLang(t))
  })
})

describe('pick for all timelines', () => {
  it('lists every language and wins over the browser, but not over a missing translation', () => {
    const other = { ...t, id: '2', lang: 'fr', defaultLang: 'fr', translations: {} }
    expect(allLangs([t, other])).toEqual(['en', 'de', 'pt-br', 'fr'])
    chooseLang('1', 'en')
    chooseLang(ALL, 'de')
    expect([shownLang(t), shownLang(other), commonLang([t, other])]).toEqual(['de', 'fr', 'de'])
  })
})
