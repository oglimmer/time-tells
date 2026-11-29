import { describe, expect, it } from 'vitest'
import { formatAgo, formatDay, formatEventDate, suggestSlug, yearTicks } from './format'

describe('formatEventDate', () => {
  it('formats by precision', () => {
    expect(formatEventDate('1969-07-20', 'year')).toBe('1969')
    expect(formatEventDate('1969-07-20', 'month')).toBe('July 1969')
    expect(formatEventDate('1969-07-20', 'day')).toBe('20 July 1969')
  })
  it('does not shift across time zones at year boundaries', () => {
    expect(formatEventDate('2000-01-01', 'day')).toBe('1 January 2000')
    expect(formatEventDate('1999-12-31', 'year')).toBe('1999')
  })
  it('keeps early years', () => {
    expect(formatEventDate('0079-08-24', 'year')).toBe('79')
  })
})

describe('suggestSlug', () => {
  it('builds a clean slug', () => {
    expect(suggestSlug('  The Moon Landing, 1969! ')).toBe('the-moon-landing-1969')
    expect(suggestSlug('Café Größe')).toBe('cafe-grosse')
    expect(suggestSlug('***')).toBe('')
  })
})

describe('formatAgo', () => {
  const now = Date.parse('2026-11-28T12:00:00Z')
  it('is relative within a week', () => {
    expect(formatAgo('2026-11-28T11:59:30Z', now)).toBe('just now')
    expect(formatAgo('2026-11-28T11:55:00Z', now)).toBe('5 minutes ago')
    expect(formatAgo('2026-11-28T09:00:00Z', now)).toBe('3 hours ago')
    expect(formatAgo('2026-11-27T09:00:00Z', now)).toBe('yesterday')
  })
  it('falls back to the date', () => {
    expect(formatAgo('2026-10-01T12:00:00Z', now)).toBe(formatDay('2026-10-01T12:00:00Z'))
  })
})

describe('yearTicks', () => {
  it('covers the range with round steps', () => {
    expect(yearTicks(1957, 2024)).toEqual([1940, 1960, 1980, 2000, 2020, 2040])
    expect(yearTicks(1800, 2000)).toEqual([1800, 1850, 1900, 1950, 2000])
  })
  it('never collapses to one tick or a fractional step', () => {
    expect(yearTicks(2024, 2024)).toEqual([2024, 2025])
    expect(yearTicks(-500, 1500).every(Number.isInteger)).toBe(true)
  })
})
