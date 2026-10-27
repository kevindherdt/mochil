import assert from 'node:assert/strict'
import test from 'node:test'
import { renderWikiEditor, wikiEditorStatus, wikiSaveFailureMessage } from '../static/wiki-editor-view.js'

const escapeHTML = value => String(value)
  .replaceAll('&', '&amp;')
  .replaceAll('<', '&lt;')
  .replaceAll('>', '&gt;')
  .replaceAll('"', '&quot;')
  .replaceAll("'", '&#39;')

test('wiki editor preserves content, constraints, and accessible status', () => {
  const html = renderWikiEditor({ title: 'Page', folder: 'Old', content: 'Body' }, 'Guides/Nested', escapeHTML)
  assert.match(html, /id="wiki-title" maxlength="300" required value="Page"/)
  assert.match(html, /id="wiki-folder" maxlength="600" value="Guides\/Nested"/)
  assert.match(html, /id="wiki-content" maxlength="2097152"/)
  assert.match(html, /id="wiki-editor-status" role="status"/)
  assert.match(html, new RegExp(wikiEditorStatus.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))
})

test('wiki editor escapes hostile persisted values without dropping unicode', () => {
  const html = renderWikiEditor({ title: '\" autofocus onfocus=bad()', content: '<script>bad()</script> 日本語' }, '<folder>', escapeHTML)
  assert.doesNotMatch(html, /<script>|value="[^"]*"\s+autofocus/)
  assert.match(html, /&lt;script&gt;bad\(\)&lt;\/script&gt; 日本語/)
  assert.match(html, /&lt;folder&gt;/)
})

test('wiki save failures keep conflict guidance and recover from malformed errors', () => {
  assert.match(wikiSaveFailureMessage(new Error('revision conflict')), /changed elsewhere/)
  assert.equal(wikiSaveFailureMessage(new Error('Storage is read-only')), 'Storage is read-only')
  assert.match(wikiSaveFailureMessage(null), /Check the connection and try again/)
  assert.match(wikiSaveFailureMessage({}), /Check the connection and try again/)
})
