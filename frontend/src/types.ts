export type DatePrecision = 'year' | 'month' | 'day'

export interface Timeline {
  id: string
  slug: string
  title: string
  description: string
  public: boolean
  ownerName: string
  lang: string // language of the main texts
  defaultLang: string // shown when the browser asks for none of the timeline's languages
  translations: Record<string, TimelineText>
  createdAt: string
  updatedAt: string
  eventCount?: number
  firstYear?: number | null // list only; null when there are no events
  lastYear?: number | null
}

export type StoryBlock =
  | { type: 'text'; text: string }
  | { type: 'image'; imageId: string; caption: string }

// Credits the event's text or images; text and url are each optional.
export interface License {
  type: 'text' | 'image'
  text?: string
  url?: string
}

export interface TimelineEvent {
  id: string
  timelineId: string
  title: string
  eventDate: string
  datePrecision: DatePrecision
  body: string
  imageId: string | null
  story: StoryBlock[]
  licenses: License[]
  translations: Record<string, EventText>
}

// Texts in one language; empty fields fall back to the main text.
export interface TimelineText {
  title: string
  description: string
}
export interface EventText {
  title: string
  body: string
  story: StoryBlock[]
  imageId?: string | null // summary image for this language; none shows the main image
}

export interface TimelineDetail extends Timeline {
  events: TimelineEvent[]
}

export interface User {
  sub: string
  name: string
  email: string
}

export type TimelineInput = Pick<Timeline, 'title' | 'description' | 'public' | 'lang' | 'defaultLang' | 'translations'> & { slug?: string }
export type EventInput = Omit<TimelineEvent, 'id' | 'timelineId'>

export interface Connection {
  id: string
  clientName: string
  createdAt: string
  lastUsedAt: string | null
}
