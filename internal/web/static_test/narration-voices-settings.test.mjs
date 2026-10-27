import test from 'node:test'
import assert from 'node:assert/strict'
import { describeVoice, voiceRowsHTML } from '../static/narration-voices-settings.js'

test('a voice is described by its language and length', () => {
  assert.equal(describeVoice({ language: 'dutch', seconds: 17.97 }), 'Dutch · 18 s recording')
  assert.equal(describeVoice({ language: 'english' }), 'English')
  assert.equal(describeVoice({}), 'English')
})

test('voice names are escaped before they reach the page', () => {
  const html = voiceRowsHTML([{ id: 'a'.repeat(32), name: '<img src=x onerror=alert(1)>', language: 'english', seconds: 12 }])
  assert.ok(!html.includes('<img'), html)
  assert.match(html, /&lt;img/)
  for (const action of ['listen', 'try', 'rename', 'delete']) assert.ok(html.includes(`data-action="${action}"`))
})

test('with no saved voices the panel says how to make one', () => {
  assert.match(voiceRowsHTML([]), /No saved voices yet/)
})
