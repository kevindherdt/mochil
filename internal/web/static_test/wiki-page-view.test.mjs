import assert from 'node:assert/strict'
import test from 'node:test'
import { renderWikiPage, wikiPagePresentation } from '../static/wiki-page-view.js'

const escapeHTML = value => String(value)
  .replaceAll('&', '&amp;')
  .replaceAll('<', '&lt;')
  .replaceAll('>', '&gt;')
  .replaceAll('"', '&quot;')
  .replaceAll("'", '&#39;')

test('active wiki page presentation keeps its established actions and context', () => {
  const view = wikiPagePresentation({ folder: 'Guides', revision: 7, updated_at: '2026-08-31T12:00:00Z' })
  assert.match(view.status, /^Guides · Revision 7 · /)
  assert.match(view.actions, /wiki-history/)
  assert.match(view.actions, /wiki-edit/)
  assert.match(view.actions, /wiki-delete/)
})

test('malformed wiki timestamps produce useful bounded status', () => {
  assert.match(wikiPagePresentation({ revision: 2, updated_at: 'bad' }).status, /Update time unavailable/)
  const deleted = wikiPagePresentation({ deleted_at: 'bad' })
  assert.match(deleted.status, /Deletion time unavailable/)
  assert.doesNotMatch(deleted.status + deleted.actions, /Invalid Date/)
  assert.match(deleted.actions, /disabled/)
})

test('wiki page escapes titles, backlink identities, and content', () => {
  const html = renderWikiPage(
    { title: '<Page>', revision: 1, updated_at: 'bad', content: '<script>bad()</script>' },
    [{ id: '\" onclick=bad()', title: '<Linked>' }],
    escapeHTML,
  )
  assert.doesNotMatch(html, /<script>|data-wiki-id="[^"]*"\s+onclick=/)
  assert.match(html, /&lt;Page&gt;/)
  assert.match(html, /data-wiki-id="&quot; onclick=bad\(\)"/)
  assert.match(html, /&lt;Linked&gt;/)
})

test('wiki page tolerates absent backlinks and persisted fields', () => {
  const html = renderWikiPage(null, null, escapeHTML)
  assert.match(html, /<h2>Untitled<\/h2>/)
  assert.doesNotMatch(html, /wiki-backlinks/)
})
