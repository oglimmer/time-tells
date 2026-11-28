import { api } from '../api'
import type { TimelineDetail } from '../types'

// shortcut: public timelines are cached for the page session without revalidation; add a background refetch if readers need live edits.
const cache = new Map<string, TimelineDetail>()

export const cachedTimeline = (slug: string) => cache.get(slug)

export async function fetchTimeline(slug: string) {
  const t = await api.publicTimeline(slug)
  cache.set(slug, t)
  return t
}
