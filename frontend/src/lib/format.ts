import type { DatePrecision } from '../types'

const formats: Record<DatePrecision, Intl.DateTimeFormatOptions> = {
  year: { year: 'numeric' },
  month: { year: 'numeric', month: 'long' },
  day: { year: 'numeric', month: 'long', day: 'numeric' },
}

/** "1969-07-20" → "1969" | "July 1969" | "20 July 1969". */
export function formatEventDate(iso: string, precision: DatePrecision): string {
  const [y, m = 1, d = 1] = iso.split('-').map(Number)
  const date = new Date(Date.UTC(0, m - 1, d))
  date.setUTCFullYear(y) // Date.UTC maps years 0–99 to 1900s
  if (Number.isNaN(date.getTime())) return iso
  return new Intl.DateTimeFormat('en-GB', { ...formats[precision], timeZone: 'UTC' }).format(date)
}

/** Title → URL slug: lowercase ASCII, words joined by "-". */
export function suggestSlug(title: string): string {
  return title
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/ß/g, 'ss')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 80)
    .replace(/-+$/, '')
}

/** ISO timestamp → "28 November 2026". */
export const formatDay = (iso: string) =>
  new Intl.DateTimeFormat('en-GB', { dateStyle: 'long' }).format(new Date(iso))

/** "just now" / "5 minutes ago" / "yesterday" within a week, else the date. */
export function formatAgo(iso: string, now = Date.now()): string {
  const s = (now - new Date(iso).getTime()) / 1000
  if (!(s < 7 * 86400)) return formatDay(iso) // also catches invalid dates
  if (s < 60) return 'just now'
  const rtf = new Intl.RelativeTimeFormat('en', { numeric: 'auto' })
  if (s < 3600) return rtf.format(-Math.floor(s / 60), 'minute')
  if (s < 86400) return rtf.format(-Math.floor(s / 3600), 'hour')
  return rtf.format(-Math.floor(s / 86400), 'day')
}
