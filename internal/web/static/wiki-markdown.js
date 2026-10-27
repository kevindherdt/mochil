/**
 * Render the deliberately small Wiki Markdown dialect.
 *
 * Escaping is injected by the shell so this renderer stays independent from
 * DOM state and can be tested with hostile vault content. The supported
 * syntax intentionally remains bounded: headings, paragraphs, block quotes,
 * unordered items, fenced code, emphasis, inline code, and [[Wiki links]].
 */
export function renderWikiMarkdown(value, escapeHTML) {
  const inline = input => escapeHTML(input)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\[\[([^\]]+)\]\]/g, (_, title) => `<button class="wiki-link" data-wiki-title="${escapeHTML(title)}">${escapeHTML(title)}</button>`)
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/\*([^*]+)\*/g, '<em>$1</em>')

  const output = []
  const lines = String(value ?? '').split('\n')
  let code = null

  for (const line of lines) {
    if (line.startsWith('```')) {
      if (code === null) code = []
      else {
        output.push(`<pre><code>${escapeHTML(code.join('\n'))}</code></pre>`)
        code = null
      }
      continue
    }
    if (code) {
      code.push(line)
      continue
    }
    const heading = line.match(/^(#{1,6})\s+(.+)/)
    if (heading) {
      output.push(`<h${heading[1].length}>${inline(heading[2])}</h${heading[1].length}>`)
      continue
    }
    if (/^\s*[-*+]\s+/.test(line)) {
      output.push(`<ul><li>${inline(line.replace(/^\s*[-*+]\s+/, ''))}</li></ul>`)
      continue
    }
    if (/^>\s+/.test(line)) {
      output.push(`<blockquote>${inline(line.replace(/^>\s+/, ''))}</blockquote>`)
      continue
    }
    output.push(line.trim() ? `<p>${inline(line)}</p>` : '')
  }
  if (code) output.push(`<pre><code>${escapeHTML(code.join('\n'))}</code></pre>`)
  return output.join('\n')
}
