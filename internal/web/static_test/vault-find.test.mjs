import test from 'node:test'
import assert from 'node:assert/strict'
import { rankPages, newPagePath, hasPageNamed } from '../static/vault-find.js'
import { wikiLinkMatches } from '../static/vault-link-complete.js'
import { backlinksHTML } from '../static/vault-backlinks.js'

const pages = [
  { id: '1', title: 'Home', path: 'Home.md' },
  { id: '2', title: 'Plan', path: 'Projects/Plan.md' },
  { id: '3', title: 'Plan', path: 'Archive/Plan.md' },
  { id: '4', title: 'Reading list', path: 'Books/Reading list.md' },
  { id: '5', title: 'Homebrew', path: 'Notes/Homebrew.md' },
]

test('pages rank exact, then prefix, then word start, then anywhere', () => {
  assert.deepEqual(rankPages(pages, 'home').map(p => p.id), ['1', '5'])
  assert.deepEqual(rankPages(pages, 'list').map(p => p.id), ['4'])
  assert.deepEqual(rankPages(pages, 'proj').map(p => p.id), ['2'])
  assert.deepEqual(rankPages(pages, 'rdl').map(p => p.id), ['4'])
  assert.equal(rankPages(pages, 'zzz').length, 0)
  assert.equal(rankPages(pages, '').length, 5)
})

test('new page paths are normalized and unsafe names refused', () => {
  assert.equal(newPagePath('Ideas'), 'Ideas.md')
  assert.equal(newPagePath('/Work/Ideas.md'), 'Work/Ideas.md')
  assert.equal(newPagePath('../x'), null)
  assert.equal(newPagePath('a//b'), null)
  assert.equal(newPagePath('   '), null)
  assert.ok(hasPageNamed(pages, 'home'))
  assert.ok(hasPageNamed(pages, 'Projects/Plan'))
  assert.ok(!hasPageNamed(pages, 'Projects/Other'))
})

test('[[ suggestions use the folder path only when a name is ambiguous', () => {
  const plan = wikiLinkMatches(pages, 'plan')
  assert.deepEqual(plan.map(m => m.name).sort(), ['Archive/Plan', 'Projects/Plan'])
  assert.equal(wikiLinkMatches(pages, 'reading')[0].name, 'Reading list')
  assert.equal(wikiLinkMatches(pages, 'reading')[0].detail, 'Books')
})

test('backlinks render escaped titles and nothing when empty', () => {
  const esc = value => String(value).replace(/</g, '&lt;')
  assert.equal(backlinksHTML([], esc), '')
  const html = backlinksHTML([{ id: 'a', title: '<b>', path: 'X/<b>.md' }], esc)
  assert.ok(html.includes('data-document="a"') && html.includes('&lt;b>') && !html.includes('<b>'))
  assert.ok(html.includes('Linked from'))
})
