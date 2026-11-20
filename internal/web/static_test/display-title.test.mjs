import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'

// The rule lives inside the module's factory, so it is lifted out here and run for real rather than grepped.
const source = await readFile(new URL('../static/book-cards.js', import.meta.url), 'utf8')
const body = source.slice(source.indexOf('function displayTitle'), source.indexOf('function bookMarkup'))
const displayTitle = new Function(`${body}; return displayTitle;`)()

test('a zero-padded series index is not part of the title', () => {
  assert.equal(displayTitle({ title: '01 Dies the Fire' }), 'Dies the Fire')
  assert.equal(displayTitle({ title: '02 Academ\'s Fury' }), "Academ's Fury")
  assert.equal(displayTitle({ title: '03 - Abaddon\'s Gate' }), "Abaddon's Gate")
})

test('a number that is the title stays the title', () => {
  assert.equal(displayTitle({ title: '1984' }), '1984')
  assert.equal(displayTitle({ title: '127 Hours' }), '127 Hours')
  assert.equal(displayTitle({ title: 'The 7 Habits' }), 'The 7 Habits')
})

test('an ordinary title is untouched, and an empty one is named', () => {
  assert.equal(displayTitle({ title: 'Neuromancer' }), 'Neuromancer')
  assert.equal(displayTitle({}), 'Untitled')
})
