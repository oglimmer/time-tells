import { describe, expect, it } from 'vitest'
import { formatEventDate, suggestSlug } from './format'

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
