import { api } from '../api'
import type { TimelineDetail } from '../types'
import { localize } from './lang'

// shortcut: public timelines are cached for the page session without revalidation; add a background refetch if readers need live edits.
const cache = new Map<string, TimelineDetail>()

export const cachedTimeline = (slug: string) => cache.get(slug)

export async function fetchTimeline(slug: string) {
  const t = localize(await api.publicTimeline(slug)) // in the reader's browser language when the timeline has it
  cache.set(slug, t)
  return t
}
