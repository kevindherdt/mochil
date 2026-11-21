import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

const source = await readFile(new URL('../static/book-cards.js', import.meta.url), 'utf8')

// The card follows the mock-up: the foot of the cover says how far in you are, and the pill under the author
// carries only what the cover cannot -- a recording, or "To read" for a book nobody has opened. The state is
// never printed twice (the card used to say "Started" on the cover and "In progress" underneath it). The rule is
// read from the source because importing the module needs the browser factory it is wrapped in.
test('every card carries a pill, and the cover carries the percentage', async () => {
  // The sheet has a pill on every card: a row where some cards have one reads as a rendering fault. The cover
  // strip keeps the reading position ("72% read"), the pill keeps one word.
  assert.match(source, /if \(book\?\.read_along\) return 'Narrated'/)
  assert.match(source, /if \(state\.finished\) return 'Read'/)
  assert.match(source, /if \(state\.label\) return 'In progress'/)
  assert.match(source, /return 'To read'/)
})

// A book opened once sits at a fraction of a percent; a bar at that width is a sliver that reads as a bug.
test('a bar is only drawn when there is a percentage to draw', async () => {
  assert.match(source, /state\.percentage >= 1/)
})

test('the foot of the cover carries the progress words and the bar', async () => {
  const css = await readFile(new URL('../static/card-shell.css', import.meta.url), 'utf8')
  assert.match(css, /\.book \.cover-foot\s*\{/)
  assert.match(css, /\.book \.cover-foot-bar::after/)
  assert.match(css, /width: var\(--progress, 0%\)/)
})

test('series cards use the same card language as single books', async () => {
  const css = await readFile(new URL('../static/card-shell.css', import.meta.url), 'utf8')
  assert.match(css, /\.series-card \.cover-frame\s*\{[^}]*border-radius/)
  assert.match(css, /\.series-card p\s*\{[^}]*border-radius: var\(--r-pill/)
})