import test from 'node:test'
import assert from 'node:assert/strict'
import { BACKDROPS, resolveBackdrop } from '../static/backdrop-controller.js'

test('automatic gives Ember its glow and everything else a flat background', () => {
  assert.equal(resolveBackdrop('', 'ember'), 'glow')
  assert.equal(resolveBackdrop('', 'twilight'), 'glow')
  assert.equal(resolveBackdrop('', 'dusk'), 'none')
  assert.equal(resolveBackdrop('aurora', 'ember'), 'aurora')
  assert.equal(resolveBackdrop('none', 'ember'), 'none')
  assert.equal(resolveBackdrop('<script>', 'bobobooks'), 'none')
})

test('every offered background has a stylesheet rule, so none is a dead choice', async () => {
  const { readFile } = await import('node:fs/promises')
  const css = await readFile(new URL('../static/backdrops.css', import.meta.url), 'utf8')
  for (const [value] of BACKDROPS.filter(([value]) => value && value !== 'none')) assert.match(css, new RegExp(`data-backdrop=${value}`), value)
})

test('a browser restoring an old value into the dropdown after load cannot make it disagree with the stored choice', async () => {
  const { mountBackdrop } = await import('../static/backdrop-controller.js')
  const listeners = {}
  const select = { value: '', addEventListener() {} }
  const view = { addEventListener: (type, fn) => { listeners[type] = fn } }
  const document = { defaultView: view, querySelector: selector => (selector === '#theme-backdrop' ? select : null) }
  const root = { dataset: { palette: 'bobobooks' } }
  const storage = { getItem: () => 'aurora' }
  globalThis.MutationObserver = class { observe() {} }
  mountBackdrop(document, root, storage)
  assert.equal(root.dataset.backdrop, 'aurora')
  select.value = 'dawn' // what a form-restore would do
  listeners.load()
  assert.equal(select.value, 'aurora')
  select.value = 'mist'
  listeners.pageshow()
  assert.equal(select.value, 'aurora')
})
