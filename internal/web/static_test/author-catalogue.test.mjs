import test from 'node:test'
import assert from 'node:assert/strict'
import { createAuthorCatalogue } from '../static/author-catalogue.js'

function fixture(requestJSON) {
  const back = {}
  const books = { innerHTML: '' }
  const index = {
    hidden: true,
    innerHTML: '',
    querySelector(selector) {
      if (selector === '.back-button') return back
      if (selector === '.series-focus-books') return books
      return null
    },
    querySelectorAll: () => [],
  }
  const elements = {
    '#series-index': index,
    '#book-catalog': {},
    '#collection-index': {},
    '#status': {},
    '#search': { value: '' },
    '#series-sentinel': {},
    '#series-load-more': {},
  }
  const catalogue = createAuthorCatalogue({
    $: selector => elements[selector],
    document: {},
    escapeHTML: String,
    requestJSON,
    createContinuousPager: () => ({ refresh() {} }),
    cards: {
      markup: book => `<article>${book.title}</article>`,
      installCoverFallbacks() {},
      releaseCovers() {},
    },
    collections: { installActions() {} },
    libraryState: { selected: () => 'books' },
    getBrowseMode: () => 'authors',
    getItemLayout: () => 'covers',
    getGroupLayout: () => 'covers',
    abortOthers() {},
    getActiveBucket: () => '',
  })
  catalogue.bind()
  return { catalogue, index, books, back, status: elements['#status'] }
}

const response = data => ({ data, response: { headers: { get: () => String(data.length) } } })

test('restoring an author missing from the lookup shows their books without claiming a count', async () => {
  const previousWindow = globalThis.window
  globalThis.window = { scrollY: 0, dispatchEvent() {} }
  try {
    const requests = []
    const { catalogue, index, books, status } = fixture(async url => {
      requests.push(url)
      if (url.startsWith('/api/authors?')) return response([])
      if (url.startsWith('/api/books?')) return response([{ title: 'Example book' }])
      throw new Error(`Unexpected request: ${url}`)
    })
    catalogue.openOnLoad('Missing Author')
    assert.equal(await catalogue.load(), true)
    assert.equal(catalogue.opened(), 'Missing Author')
    assert.match(index.innerHTML, /<h2>Missing Author<\/h2>/)
    assert.doesNotMatch(index.innerHTML, /\b0 books\b/)
    assert.match(books.innerHTML, /Example book/)
    assert.equal(status.textContent, '')
    const request = new URL(requests[1], 'https://example.invalid')
    assert.equal(requests.length, 2)
    assert.equal(request.pathname, '/api/books')
    assert.equal(request.searchParams.get('author'), 'Missing Author')
    assert.equal(request.searchParams.get('library'), 'books')
  } finally {
    globalThis.window = previousWindow
  }
})
