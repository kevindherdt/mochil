import test from 'node:test'
import assert from 'node:assert/strict'
import { wikiTree, renderWikiTree } from '../static/wiki-tree.js'

test('wiki tree creates nested folders and keeps root pages', () => {
  const pages = [
    { id: 'a', title: 'Root', updated_at: '2026-01-01' },
    { id: 'b', title: 'Deep', folder: 'Books/Fantasy', updated_at: '2026-01-01' },
  ]
  const tree = wikiTree(pages, ['Empty/Nested'])
  assert.equal(tree.pages[0].title, 'Root')
  assert.equal(tree.folders.get('Books').folders.get('Fantasy').pages[0].title, 'Deep')
  assert.ok(tree.folders.get('Empty').folders.get('Nested'))
  const html = renderWikiTree(tree, value => value, 'b')
  assert.match(html, /wiki-folder/)
  assert.match(html, /class="wiki-page active"/)
  assert.match(html, /data-drop-folder="Empty\/Nested"/)
})

test('a folder matching a page title renders as that page branch', () => {
  const pages = [
    { id: 'parent', title: 'Project', updated_at: '2026-01-01' },
    { id: 'child', title: 'Plan', folder: 'Project', updated_at: '2026-01-01' },
  ]
  const html = renderWikiTree(wikiTree(pages), value => value)
  assert.match(html, /wiki-page-branch/)
  assert.match(html, /data-drop-folder="Project"/)
})
