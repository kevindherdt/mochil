import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'

test('native select menus inherit explicit theme colors', async () => {
  const css = await readFile(new URL('../static/app.css', import.meta.url), 'utf8')
  assert.match(css, /select (?:option\s*,\s*select optgroup|optgroup\s*,\s*select option)\s*\{\s*background:\s*var\(--surface\);\s*color:\s*var\(--text\)/)
})

test('default web palette shares the softer Android Espresso and Oat surfaces', async () => {
  const css = await readFile(new URL('../static/theme-tokens.css', import.meta.url), 'utf8')
  assert.match(css, /data-palette="bobobooks".*data-theme="dark"/)
  assert.match(css, /--bg:\s*#211d1a/)
  assert.match(css, /--surface:\s*#2a2521/)
  assert.match(css, /data-palette="bobobooks".*data-theme="light"/)
  assert.match(css, /--bg:\s*#f1e8dc/)
  assert.match(css, /--surface:\s*#f8f0e6/)
  assert.match(css, /--accent:\s*#bd5232/)
})
