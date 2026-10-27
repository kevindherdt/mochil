import assert from 'node:assert/strict'
import test from 'node:test'
import { renderWikiComparison, renderWikiHistory } from '../static/wiki-history-view.js'

const escapeHTML = value => String(value).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;')

test('wiki history renders bounded revision actions and safe timestamps', () => {
  const html = renderWikiHistory([{ revision: 4, saved_at: '2026-08-31T12:00:00Z' }, { revision: 'bad', saved_at: 'bad' }], escapeHTML)
  assert.match(html, /Revision 4/)
  assert.match(html, /data-wiki-compare="1"/)
  assert.match(html, /data-wiki-revision="0"/)
  assert.match(html, /Saved time unavailable/)
  assert.doesNotMatch(html, /Invalid Date/)
})

test('wiki history has a useful empty state for malformed responses', () => {
  assert.match(renderWikiHistory(null, escapeHTML), /No earlier versions/)
})

test('wiki comparison escapes changed and oversized snapshot content', () => {
  const changed = renderWikiComparison({ revision: 2, content: '<old>' }, { content: '<new>' }, escapeHTML)
  assert.match(changed, /Changes from revision 2/)
  assert.doesNotMatch(changed, /<old>|<new>/)
  const huge = 'a\n'.repeat(5001)
  const fallback = renderWikiComparison({ content: `<script>${huge}` }, { content: 'different' }, escapeHTML)
  assert.match(fallback, /too large/)
  assert.doesNotMatch(fallback, /<script>/)
})

test('wiki comparison explains unchanged text', () => {
  assert.match(renderWikiComparison({ content: 'same' }, { content: 'same' }, escapeHTML), /text is unchanged/i)
})
