import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

const staticRoot = new URL('../static/', import.meta.url)

// Bug: on wide desktop screens (1440px+), the Home/Discover card grids (book-grid,
// series-cover-grid and the shared media-grid.css grids) use auto-fill columns sized
// in 1fr, which creates empty trailing column *tracks* that still occupy row width.
// A handful of items then sits pinned to the left edge, leaving a large, intentional-
// looking empty area to the right and (because rows stop early) below. The same grid
// is reused to show search results, so 1-2 results end up as a single small card in
// the top-left corner of an otherwise empty page.
//
// Fix: cap the column's maximum width (instead of letting it stretch via 1fr to fill
// the full row) and center the occupied columns with justify-content, so a short grid
// reads as an intentional, centered block instead of a left-pinned fragment, on any
// screen from 1024 to 1920px, while narrower layouts (<=760px) are untouched.

test('book and series grids cap column width and centre a short row instead of hugging the left edge', async () => {
  const css = await readFile(new URL('card-surface.css', staticRoot), 'utf8')
  const block = css.match(/@media \(min-width: 761px\) \{\s*\.book-grid, \.series-cover-grid \{([^}]*)\}/)
  assert.ok(block, 'book-grid / series-cover-grid rule should exist inside the 761px breakpoint')
  const body = block[1]
  assert.match(body, /grid-template-columns:\s*repeat\(auto-fit,\s*minmax\(196px,\s*\d+px\)\)/, 'columns must have a capped maximum width and collapse empty tracks (auto-fit), not reserve blank ones (auto-fill/1fr)')
  assert.match(body, /justify-content:\s*center/, 'a short row of cards must be centred, not left-aligned')
})

test('the shared media grid (music, podcasts, audiobooks, documents) also caps width and centres', async () => {
  const css = await readFile(new URL('media-grid.css', staticRoot), 'utf8')
  const block = css.match(/@media \(min-width: 761px\) \{[\s\S]*?\.document-grid[\s\S]*?\)\s*\{([^}]*)\}/)
  assert.ok(block, 'the shared grid rule should exist inside the 761px breakpoint')
  const body = block[1]
  assert.match(body, /grid-template-columns:\s*repeat\(auto-fit,\s*minmax\(var\(--grid-min, 196px\),\s*var\(--grid-max,\s*\d+px\)\)\)/, 'columns must have a capped maximum width and collapse empty tracks')
  assert.match(body, /justify-content:\s*center/, 'a short row of cards must be centred, not left-aligned')
})

test('a wider breakpoint gives very wide desktop screens a bit more room per column', async () => {
  const css = await readFile(new URL('card-surface.css', staticRoot), 'utf8')
  assert.match(css, /@media \(min-width: 1440px\) \{\s*\.book-grid, \.series-cover-grid \{[^}]*grid-template-columns:\s*repeat\(auto-fit,\s*minmax\(196px,\s*\d+px\)\)/)
})
