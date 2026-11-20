import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

const source = await readFile(new URL('../static/book-cards.js', import.meta.url), 'utf8')

test('the card pill names the recording, never the reading state the cover already shows', async () => {
  // Importing the module needs the browser factory it is wrapped in; the rule is small enough to read here,
  // and the shape check below is what stops the redundancy coming back.
  assert.match(source, /if \(book\?\.read_along\) return 'Narrated'/)
  assert.doesNotMatch(source, /'In progress'/)
  assert.doesNotMatch(source, /return 'To read'/)
})

test('the foot of the cover carries the progress words and the bar', async () => {
  const css = await readFile(new URL('../static/card-shell.css', import.meta.url), 'utf8')
  assert.match(css, /\.book \.cover-foot\s*\{/)
  assert.match(css, /\.book \.cover-foot-bar::after/)
  assert.match(css, /width: var\(--progress, 0%\)/)
})
