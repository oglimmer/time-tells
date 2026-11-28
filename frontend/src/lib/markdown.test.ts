import { describe, expect, it } from 'vitest'
import { renderMarkdown } from './markdown'

describe('renderMarkdown', () => {
  it('renders bold', () => {
    expect(renderMarkdown('**b**')).toContain('<strong>b</strong>')
  })

  it('turns a single newline into <br>', () => {
    expect(renderMarkdown('one\ntwo')).toMatch(/one<br>\s*two/)
  })

  it('escapes raw HTML', () => {
    const out = renderMarkdown('<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>')
    expect(out).not.toMatch(/<script/i)
    expect(out).not.toMatch(/<img/i)
    expect(out).toContain('&lt;script&gt;')
  })

  it('drops javascript: links', () => {
    expect(renderMarkdown('[x](javascript:alert(1))')).not.toContain('href="javascript:')
  })

  it('does not render images', () => {
    expect(renderMarkdown('![a](https://example.com/a.png)')).not.toContain('<img')
  })

  it('opens links in a new tab with a safe rel', () => {
    const out = renderMarkdown('[x](https://example.com)')
    expect(out).toContain('href="https://example.com"')
    expect(out).toContain('target="_blank"')
    expect(out).toContain('rel="noopener noreferrer nofollow"')
  })

  it('renders links as spans when links are off', () => {
    const out = renderMarkdown('[x](https://example.com) and https://example.org', { links: false })
    expect(out).not.toContain('<a')
    expect(out).toContain('<span class="md-link">x</span>')
  })

  it('keeps plain text readable', () => {
    expect(renderMarkdown('Just a plain sentence.')).toBe('<p>Just a plain sentence.</p>\n')
  })
})
