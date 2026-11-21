import assert from 'node:assert/strict'
import test from 'node:test'
import { dockLift } from '../static/dock.js'

// Chrome on Android draws its toolbar outside the visual viewport. A bar pinned to `bottom: 0` of the layout
// viewport therefore floats above the screen edge while that toolbar is showing, and drops onto it once the
// toolbar collapses on scroll -- the "dock moves up when I scroll to the top" symptom.

test('a toolbar in the way lifts the dock by exactly its height', () => {
  assert.equal(dockLift(844, { height: 788, offsetTop: 0 }), 56)
})

test('toolbar hidden means the dock sits on the edge', () => {
  assert.equal(dockLift(844, { height: 844, offsetTop: 0 }), 0)
})

test('a keyboard or a scrolled visual viewport is accounted for too', () => {
  assert.equal(dockLift(844, { height: 700, offsetTop: 40 }), 104)
})

test('a visual viewport taller than the layout viewport never pushes the dock down', () => {
  assert.equal(dockLift(700, { height: 740, offsetTop: 0 }), 0)
})

test('no visual viewport API (desktop, tests without one) means no lift', () => {
  assert.equal(dockLift(900, undefined), 0)
  assert.equal(dockLift(900, { height: 0, offsetTop: 0 }), 0)
})
