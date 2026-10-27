import assert from 'node:assert/strict'
import test from 'node:test'
import { renderWikiMarkdown } from '../static/wiki-markdown.js'

const escapeHTML = value => String(value)
  .replaceAll('&', '&amp;')
  .replaceAll('<', '&lt;')
  .replaceAll('>', '&gt;')
  .replaceAll('"', '&quot;')
  .replaceAll("'", '&#39;')

test('wiki markdown preserves the supported compact dialect', () => {
  const html = renderWikiMarkdown('# Page\nText with **weight**, *voice*, `code`, and [[Other]].\n> Quote\n- Item', escapeHTML)
  assert.match(html, /<h1>Page<\/h1>/)
  assert.match(html, /<strong>weight<\/strong>/)
  assert.match(html, /<em>voice<\/em>/)
  assert.match(html, /<code>code<\/code>/)
  assert.match(html, /data-wiki-title="Other"/)
  assert.match(html, /<blockquote>Quote<\/blockquote>/)
  assert.match(html, /<ul><li>Item<\/li><\/ul>/)
})

test('wiki markdown escapes hostile prose, links, and fenced code', () => {
  const html = renderWikiMarkdown('<img src=x onerror=alert(1)>\n[[\" onclick=alert(2)]]\n```\n<script>alert(3)</script>', escapeHTML)
  assert.doesNotMatch(html, /<img|<script/)
  assert.doesNotMatch(html, /data-wiki-title="[^"]*"\s+onclick=/)
  assert.match(html, /&lt;img/)
  assert.match(html, /&lt;script&gt;/)
  assert.match(html, /&amp;quot;/)
})

test('wiki markdown accepts empty and non-string persisted content safely', () => {
  assert.equal(renderWikiMarkdown(null, escapeHTML), '')
  assert.equal(renderWikiMarkdown(42, escapeHTML), '<p>42</p>')
})
