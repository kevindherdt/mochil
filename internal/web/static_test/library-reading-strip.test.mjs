import test from 'node:test'
import assert from 'node:assert/strict'
import { readingCardHTML } from '../static/library-reading-strip.js'

const escapeHTML = value => String(value).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c])

test('a currently-reading card shows cover, kind, title, author and a progress line', () => {
  const html = readingCardHTML({ title: 'Dune', authors: ['Frank Herbert'], format: 'epub', fraction: 0.68, read_url: '/read/x', cover_url: '/c.jpg' }, escapeHTML)
  assert.match(html, /href="\/read\/x"/)
  assert.match(html, />EPUB</)
  assert.match(html, /68% read/)
  assert.match(html, /--progress:68%/)
  assert.match(html, /Frank Herbert/)
})
