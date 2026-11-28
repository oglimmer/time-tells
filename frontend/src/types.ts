export type DatePrecision = 'year' | 'month' | 'day'

export interface Timeline {
  id: string
  slug: string
  title: string
  description: string
  createdAt: string
  updatedAt: string
  eventCount?: number
}

export type StoryBlock =
  | { type: 'text'; text: string }
  | { type: 'image'; imageId: string; caption: string }

export interface TimelineEvent {
  id: string
  timelineId: string
  title: string
  eventDate: string
  datePrecision: DatePrecision
  body: string
  imageId: string | null
  story: StoryBlock[]
}

export interface TimelineDetail extends Timeline {
  events: TimelineEvent[]
}

export interface User {
  sub: string
  name: string
  email: string
}

export type TimelineInput = Pick<Timeline, 'title' | 'description'> & { slug?: string }
export type EventInput = Omit<TimelineEvent, 'id' | 'timelineId'>

export interface Connection {
  id: string
  clientName: string
  createdAt: string
  lastUsedAt: string | null
}
