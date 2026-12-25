// A small, safe Markdown subset for AI replies: code blocks, inline code,
// bold, italics, headings, lists and links (shown as text). Everything is
// HTML-escaped first.

const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

function inline(s: string): string {
  return esc(s)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<b>$1</b>')
    .replace(/(^|[^*])\*([^*\s][^*]*)\*/g, '$1<i>$2</i>')
    .replace(/\[([^\]]+)\]\(([^)]+)\)/g, '$1 ($2)')
}

export function renderMarkdown(src: string): string {
  const out: string[] = []
  const lines = src.replace(/\r\n/g, '\n').split('\n')
  let i = 0
  let list: 'ul' | 'ol' | '' = ''
  const closeList = () => {
    if (list) out.push(`</${list}>`)
    list = ''
  }
  while (i < lines.length) {
    const l = lines[i]
    const fence = l.match(/^\s*```(\w*)/)
    if (fence) {
      closeList()
      const code: string[] = []
      i++
      while (i < lines.length && !/^\s*```/.test(lines[i])) code.push(lines[i++])
      i++
      out.push(`<pre class="md-code">${esc(code.join('\n'))}</pre>`)
      continue
    }
    const h = l.match(/^(#{1,4})\s+(.*)/)
    const ul = l.match(/^\s*[-*•]\s+(.*)/)
    const ol = l.match(/^\s*\d+[.)]\s+(.*)/)
    if (h) {
      closeList()
      out.push(`<div class="md-h">${inline(h[2])}</div>`)
    } else if (ul || ol) {
      const kind = ul ? 'ul' : 'ol'
      if (list !== kind) {
        closeList()
        out.push(`<${kind}>`)
        list = kind
      }
      out.push(`<li>${inline((ul ?? ol)![1])}</li>`)
    } else if (!l.trim()) {
      closeList()
      out.push('<div class="md-gap"></div>')
    } else {
      closeList()
      out.push(`<p>${inline(l)}</p>`)
    }
    i++
  }
  closeList()
  return out.join('')
}
