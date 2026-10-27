import assert from 'node:assert/strict'
import test from 'node:test'
import { createAudioArtworkLoader } from '../static/audio-artwork-loader.js'

test('audio artwork waits for the viewport and preserves the container fallback', async () => {
  let observer
  class Observer {
    constructor(callback) { this.callback = callback; this.observed = []; this.released = [] ; observer = this }
    observe(element) { this.observed.push(element) }
    unobserve(element) { this.released.push(element) }
  }
  const image = {
    dataset: {},
    isConnected: true,
    complete: true,
    addEventListener() {},
  }
  let child = null
  const element = {
    ownerDocument: { createElement: () => image },
    querySelector: selector => selector === 'img' || selector === 'img[data-src]' ? child : null,
    append: value => { child = value },
  }
  const loader = createAudioArtworkLoader({ IntersectionObserverClass: Observer })
  loader.load(element, '/cover.jpg')
  assert.deepEqual(observer.observed, [element])
  assert.equal(image.src, undefined)
  observer.callback([{ isIntersecting: true, target: element }])
  await Promise.resolve()
  assert.equal(image.src, '/cover.jpg')
  assert.deepEqual(observer.released, [element])
})

test('focused artwork bypasses viewport observation with high fetch priority', async () => {
  let observed = false
  class Observer {
    constructor() {}
    observe() { observed = true }
    unobserve() {}
  }
  const image = { dataset: {}, isConnected: true, complete: true, addEventListener() {} }
  let child = null
  const element = {
    ownerDocument: { createElement: () => image },
    querySelector: selector => selector === 'img' || selector === 'img[data-src]' ? child : null,
    append: value => { child = value },
  }

  createAudioArtworkLoader({ IntersectionObserverClass: Observer }).load(element, '/focused.jpg', true)
  await Promise.resolve()

  assert.equal(observed, false)
  assert.equal(image.fetchPriority, 'high')
  assert.equal(image.src, '/focused.jpg')
})
