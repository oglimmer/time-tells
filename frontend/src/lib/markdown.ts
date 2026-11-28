import MarkdownIt from 'markdown-it'

// Security boundary (no DOMPurify on purpose): html:false escapes raw HTML, the image rule is off,
// and markdown-it's default validateLink drops javascript:/vbscript:/file:/data: links.
const md = new MarkdownIt({ html: false, breaks: true, linkify: true, typographer: false })
md.disable('image')

md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
  // Inside an outer link (e.g. a whole clickable card) nested <a> is invalid, so render a span.
  if (env?.noLinks) return '<span class="md-link">'
  tokens[idx].attrSet('target', '_blank')
  tokens[idx].attrSet('rel', 'noopener noreferrer nofollow')
  return self.renderToken(tokens, idx, options)
}
md.renderer.rules.link_close = (tokens, idx, options, env, self) =>
  env?.noLinks ? '</span>' : self.renderToken(tokens, idx, options)

export function renderMarkdown(src: string, opts: { links?: boolean } = {}): string {
  return md.render(src, { noLinks: opts.links === false })
}
