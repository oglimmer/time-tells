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
