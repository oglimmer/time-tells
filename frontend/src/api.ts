import type { Connection, EventInput, Timeline, TimelineDetail, TimelineEvent, TimelineInput, User } from './types'

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message)
  }
}

async function request<T>(path: string, opts: RequestInit = {}): Promise<T> {
  const headers = new Headers(opts.headers)
  if (opts.body && !(opts.body instanceof FormData)) headers.set('Content-Type', 'application/json')
  const res = await fetch(path, { ...opts, headers, credentials: 'same-origin' })
  if (!res.ok) {
    let msg = res.statusText || `Request failed (${res.status})`
    try {
      const d = await res.json()
      if (d?.error) msg = d.error
    } catch {
      /* non-JSON error body */
    }
    throw new ApiError(res.status, msg)
  }
  return res.status === 204 ? (undefined as T) : (res.json() as Promise<T>)
}

const json = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) })

export const errMsg = (e: unknown, fallback = 'Something went wrong.') =>
  e instanceof Error && e.message ? e.message : fallback
export const errStatus = (e: unknown) => (e instanceof ApiError ? e.status : 0)

export const imageUrl = (id: string) => `/api/images/${encodeURIComponent(id)}`

const id = encodeURIComponent

export const api = {
  publicTimelines: () => request<Timeline[]>('/api/public/timelines'),
  publicTimeline: (slug: string) => request<TimelineDetail>(`/api/public/timelines/${id(slug)}`),

  me: () => request<User>('/api/me'),
  deleteAccount: () => request<{ url: string }>('/api/me', { method: 'DELETE' }),
  logout: () => request<{ url: string }>('/auth/logout', { method: 'POST' }), // url: provider logout, may be empty

  timelines: () => request<Timeline[]>('/api/admin/timelines'),
  timeline: (tid: string) => request<TimelineDetail>(`/api/admin/timelines/${id(tid)}`),
  createTimeline: (b: TimelineInput) => request<Timeline>('/api/admin/timelines', json('POST', b)),
  updateTimeline: (tid: string, b: Required<TimelineInput>) =>
    request<Timeline>(`/api/admin/timelines/${id(tid)}`, json('PUT', b)),
  deleteTimeline: (tid: string) => request<void>(`/api/admin/timelines/${id(tid)}`, { method: 'DELETE' }),

  connections: () => request<Connection[]>('/api/admin/connections'),
  deleteConnection: (cid: string) => request<void>(`/api/admin/connections/${id(cid)}`, { method: 'DELETE' }),

  createEvent: (tid: string, b: EventInput) =>
    request<TimelineEvent>(`/api/admin/timelines/${id(tid)}/events`, json('POST', b)),
  updateEvent: (eid: string, b: EventInput) => request<TimelineEvent>(`/api/admin/events/${id(eid)}`, json('PUT', b)),
  deleteEvent: (eid: string) => request<void>(`/api/admin/events/${id(eid)}`, { method: 'DELETE' }),

  uploadImage: (file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    return request<{ id: string }>('/api/admin/images', { method: 'POST', body: fd })
  },
  imageFromUrl: (url: string) => request<{ id: string }>('/api/admin/images/from-url', json('POST', { url })),
}
