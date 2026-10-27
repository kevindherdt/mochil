import assert from 'node:assert/strict'
import test from 'node:test'
import { wikiFailureMessage, wikiSaveFailureMessage } from '../static/wiki-errors.js'

test('wiki request failures preserve useful server messages', () => {
  assert.equal(wikiFailureMessage(new Error('Storage is read-only')), 'Storage is read-only')
  assert.equal(wikiFailureMessage({ message: '  Permission denied  ' }), 'Permission denied')
})

test('wiki request failures recover from malformed rejection values', () => {
  assert.match(wikiFailureMessage(null), /Check the connection and try again/)
  assert.equal(wikiFailureMessage({}, 'Try later.'), 'Try later.')
})

test('wiki save conflicts retain merge guidance', () => {
  assert.match(wikiSaveFailureMessage(new Error('revision conflict')), /changed elsewhere/)
  assert.match(wikiSaveFailureMessage(null), /page could not be saved/)
})
