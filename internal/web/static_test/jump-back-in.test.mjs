import assert from 'node:assert/strict'
import test from 'node:test'
import { jumpCardHTML, jumpDetail, kindLabel, mergeJumpItems } from '../static/jump-back-in.js'

const escapeHTML = value => String(value).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('"', '&quot;')
const book = (id, at, extra = {}) => ({ id, library_id: 'b', library_kind: 'books', title: id, authors: ['A'], cover_url: '/c', read_url: '/r/' + id, fraction: 0.5, updated_at: at, ...extra })
const video = (id, at, extra = {}) => ({ id, library_id: 'v', library_kind: 'video', title: id, stream_url: '/s', progress: { position_seconds: 600, duration_seconds: 1800, updated_at: at, ...extra } })
const audio = (id, at, kind = 'audiobooks') => ({ id, library_id: 'a', library_kind: kind, title: id, progress: { position_seconds: 10, duration_seconds: 4000, updated_at: at } })

test('everything in progress is merged, newest activity first, without finished, dismissed or music', () => {
  const merged = mergeJumpItems({
    books: [book('old', 1), book('done', 9, { finished: true })],
    videos: [video('show', 5), video('hidden', 8, { dismissed: true }), { ...video('nostream', 7), stream_url: '' }],
    audios: [audio('story', 3), audio('song', 6, 'music')],
  })
  assert.deepEqual(merged.map(entry => entry.item.id), ['show', 'story', 'old'])
  assert.deepEqual(merged.map(entry => entry.type), ['video', 'audio', 'book'])
})

test('libraries that are hidden stay out, and the row is capped', () => {
  const many = Array.from({ length: 9 }, (_, i) => book('b' + i, i))
  assert.equal(mergeJumpItems({ books: many }, () => true, 6, 9).length, 6)
  assert.equal(mergeJumpItems({ books: many }, id => id !== 'b').length, 0)
})

test('details speak the language of each kind', () => {
  assert.equal(jumpDetail({ type: 'book', item: book('x', 1) }), '50% read')
  assert.equal(jumpDetail({ type: 'video', item: video('x', 1) }), '20 min left')
  assert.equal(jumpDetail({ type: 'audio', item: audio('x', 1) }), '1 h 6 min left')
  assert.equal(kindLabel({ library_kind: 'light-novels' }), 'Novel')
  assert.equal(kindLabel({ library_kind: 'mystery' }), 'Media')
})

test('a book card is a link, a video card is a button, and both carry their type tag and escape the title', () => {
  const b = jumpCardHTML({ type: 'book', item: { ...book('x', 1), title: '<b>"x"' } }, escapeHTML)
  assert.match(b, /^<a class="jump-card" href="\/r\/x"/)
  assert.match(b, /jump-tag">Book</)
  assert.doesNotMatch(b, /<b>/)
  const v = jumpCardHTML({ type: 'video', item: video('x', 1) }, escapeHTML)
  assert.match(v, /^<button type="button" class="jump-card" data-jump-type="video" data-library="v" data-item="x"/)
  assert.match(v, /jump-tag">Video</)
})

test('no kind crowds out the others: the newest three of each, ordered together', () => {
  const books = Array.from({ length: 6 }, (_, i) => book('b' + i, 100 - i))
  const merged = mergeJumpItems({ books, videos: [video('show', 1)], audios: [audio('story', 2)] })
  assert.deepEqual(merged.map(entry => entry.item.id), ['b0', 'b1', 'b2', 'story', 'show'])
})

test('a card with art carries it as a backdrop variable, with quotes and brackets in the address made safe', () => {
  const html = jumpCardHTML({ type: 'book', item: { ...book('x', 1), cover_url: "/c/it's (1).jpg" } }, escapeHTML)
  assert.match(html, /style="--art:url\('\/c\/it%27s%20%281%29\.jpg'\)"/)
})
