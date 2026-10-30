import test from 'node:test'
import assert from 'node:assert/strict'
import { BACKDROPS, resolveBackdrop } from '../static/backdrop-controller.js'

test('automatic gives Ember its glow and everything else a flat background', () => {
  assert.equal(resolveBackdrop('', 'ember'), 'glow')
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
