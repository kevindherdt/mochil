import test from 'node:test'
import assert from 'node:assert/strict'
import { visibleCatalogueBucket } from '../static/catalog-scroll-position.js'

const item = (bucket, bottom) => ({ dataset: { bucket }, getBoundingClientRect: () => ({ bottom }) })

test('scroll tracking reports the first catalogue item below the sticky content edge', () => {
  assert.equal(visibleCatalogueBucket([item('A', 80), item('B', 130), item('C', 200)], 100), 'B')
})

test('scroll tracking has safe fallbacks at the end and for symbol buckets', () => {
  assert.equal(visibleCatalogueBucket([item('', 120)], 100), '#')
  assert.equal(visibleCatalogueBucket([item('Z', 80)], 100), '')
})
