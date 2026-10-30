import test from 'node:test'
import assert from 'node:assert/strict'
import { mountLook } from '../static/editor-look.js'

test('the look is remembered and toggles between classic and modern', () => {
  const store = new Map()
  const storage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v) }
  let click
  const button = { addEventListener: (_, fn) => { click = fn }, setAttribute() {}, textContent: '' }
  const body = { dataset: {} }
  mountLook(button, body, storage)
  assert.equal(body.dataset.look, 'classic')
  click()
  assert.equal(body.dataset.look, 'modern')
  assert.equal(button.textContent, 'Look: Modern')
  const again = { dataset: {} }
  mountLook(null, again, storage)
  assert.equal(again.dataset.look, 'modern')
})
