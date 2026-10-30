import test from 'node:test'
import assert from 'node:assert/strict'
import { bottomNavTabs } from '../static/bottom-nav.js'

const opt = (...names) => names.map(name => ({ value: name, label: name }))

test('few libraries all become tabs', () => {
  const { tabs, more } = bottomNavTabs(opt('Home', 'Books', 'Music', 'Video'), 'Home')
  assert.equal(tabs.length, 4); assert.equal(more.length, 0)
})

test('many libraries: four tabs and the rest under More', () => {
  const { tabs, more } = bottomNavTabs(opt('Home', 'Books', 'Music', 'Video', 'Docs', 'Notes'), 'Books')
  assert.deepEqual(tabs.map(t => t.value), ['Home', 'Books', 'Music', 'Video'])
  assert.deepEqual(more.map(t => t.value), ['Docs', 'Notes'])
})

test('a library under More that is open still shows as a tab', () => {
  const { tabs, more } = bottomNavTabs(opt('Home', 'Books', 'Music', 'Video', 'Docs', 'Notes'), 'Notes')
  assert.ok(tabs.some(t => t.value === 'Notes')); assert.equal(tabs.length, 4)
  assert.ok(!more.some(t => t.value === 'Notes')); assert.equal(tabs.length + more.length, 6)
})
