import assert from 'node:assert/strict'
import test from 'node:test'
import { wikiPurgeState, wikiTrashRetentionMilliseconds } from '../static/wiki-retention.js'

test('wiki purge becomes eligible only after seven complete days', () => {
  const deleted = Date.parse('2026-08-01T10:00:00Z')
  assert.equal(wikiPurgeState(deleted, deleted + wikiTrashRetentionMilliseconds - 1).eligible, false)
  const state = wikiPurgeState(deleted, deleted + wikiTrashRetentionMilliseconds)
  assert.equal(state.eligible, true)
  assert.equal(state.purgeAt.toISOString(), '2026-08-08T10:00:00.000Z')
})

test('invalid deletion dates never enable purge', () => {
  assert.equal(wikiPurgeState('not-a-date').eligible, false)
})
