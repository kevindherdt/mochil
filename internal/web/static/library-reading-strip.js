import { bookReadingState } from './book-progress.js?v=2'

const LIMIT = 6
const FRESH_MS = 20_000

/** One in-progress book: cover on the left, then kind tag, title, author and a progress line. */
export function readingCardHTML(book, escapeHTML) {
  const state = bookReadingState({ reading_progress: { fraction: book.fraction, finished: book.finished } })
  const authors = (book.authors || []).join(', ')
  const tag = escapeHTML((book.format || 'book').toUpperCase())
  return `<a class="reading-card" href="${escapeHTML(book.read_url)}" data-family="book">
    <span class="reading-cover"><img class="cover" decoding="async" data-src="${escapeHTML(book.cover_url || '')}" data-title="${escapeHTML(book.title || '')}" alt=""></span>
    <span class="reading-copy"><span class="jump-tag">${tag}</span><strong>${escapeHTML(book.title || 'Untitled')}</strong>${authors ? `<small>${escapeHTML(authors)}</small>` : ''}
      <span class="reading-meter"><span class="reading-meter-label"><span>${state.percentage}% read</span></span><span class="reading-meter-bar" style="--progress:${state.percentage}%"></span></span></span>
  </a>`
}

/** "Currently reading" above the shelves of a book library: what is in progress in this library, with a progress line each. */
export function createReadingStrip({ $, document, escapeHTML, requestJSON, libraryState, cards }) {
  let section, loaded = { id: '', at: 0 }, request = 0
  function element() {
    if (section) return section
    section = document.createElement('section')
    section.className = 'reading-strip'
    section.id = 'reading-strip'
    section.hidden = true
    section.setAttribute('aria-label', 'Currently reading')
    $('#series-index').before(section)
    return section
  }
  function hide() { if (section) section.hidden = true }
  async function load() {
    const host = element(), id = libraryState.selected(), mine = ++request
    if (loaded.id === id && Date.now() - loaded.at < FRESH_MS) { host.hidden = !host.querySelector('.reading-card'); return }
    try {
      const result = await requestJSON(`/api/reading?${new URLSearchParams({ library: id, limit: 12 })}`)
      if (mine !== request) return
      const books = (Array.isArray(result.data) ? result.data : []).filter(book => !book.finished && Number(book.fraction) > 0).slice(0, LIMIT)
      loaded = { id, at: Date.now() }
      host.innerHTML = books.length
        ? `<div class="reading-head"><h2>Currently reading</h2><p>Pick up where you left off</p></div><div class="reading-track">${books.map(book => readingCardHTML(book, escapeHTML)).join('')}</div>`
        : ''
      host.hidden = !books.length
      cards.installCoverFallbacks(host)
    } catch (_) { if (mine === request) host.hidden = true }
  }
  return { hide, load }
}
