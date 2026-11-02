import { headphones } from './read-along-badge.js?v=2'

const LABELS = { books: 'Book', lightnovels: 'Light novel', 'light-novels': 'Light novel', novels: 'Light novel', manga: 'Manga', comics: 'Comic', movies: 'Movie', tv: 'TV show', video: 'Video', anime: 'Anime', music: 'Music', audiobooks: 'Audiobook', podcasts: 'Podcast' }

/** One line icon per kind of library (24px grid); its colour comes from kind-colors.css. A book is the fallback. */
const ICONS = {
  books: '<path d="M12 6.5C10.3 5.2 8 4.8 4 5v13c4-.2 6.3.2 8 1.5 1.7-1.3 4-1.7 8-1.5V5c-4-.2-6.3.2-8 1.5ZM12 6.5v13"/>',
  lightnovels: '<path d="M7 4h10v16l-5-3-5 3V4Z"/>',
  manga: '<path d="M4 4h7v7H4zM13 4h7v4h-7zM13 10h7v10h-7zM4 13h7v7H4z"/>',
  comics: '<path d="M4 5h16v11H9l-5 4V5Z"/>',
  movies: '<path d="M4 5h16v14H4zM8 5v14M16 5v14M4 9h4M4 15h4M16 9h4M16 15h4"/>',
  tv: '<path d="M4 7h16v11H4zM9 3l3 4 3-4"/>',
  anime: '<path d="m12 3 2.4 6.6L21 12l-6.6 2.4L12 21l-2.4-6.6L3 12l6.6-2.4z"/>',
  music: '<path d="M9 18V6l10-2v12M9 18a3 3 0 1 1-3-3M19 16a3 3 0 1 1-3-3"/>',
  audiobooks: '<path d="M4 14v-2a8 8 0 0 1 16 0v2M4 14h4v6H4zM16 14h4v6h-4z"/>',
  podcasts: '<path d="M12 3a3 3 0 0 1 3 3v5a3 3 0 0 1-6 0V6a3 3 0 0 1 3-3ZM6 11a6 6 0 0 0 12 0M12 17v4"/>',
}
const ALIASES = { 'light-novels': 'lightnovels', novels: 'lightnovels', video: 'anime', mixed: 'books', calibre: 'books' }
export const kindIcon = item => {
  const kind = item.library_kind
  return `<svg class="kind-icon" viewBox="0 0 24 24" aria-hidden="true">${ICONS[ALIASES[kind] || kind] || ICONS.books}</svg>`
}

const PLAY = '<path d="m8 5 11 7-11 7V5Z"/>'
const BOOK = '<path d="M12 6.5C10.3 5.2 8 4.8 4 5v13c4-.2 6.3.2 8 1.5 1.7-1.3 4-1.7 8-1.5V5c-4-.2-6.3.2-8 1.5ZM12 6.5v13"/>'

export const kindLabel = item => LABELS[item.library_kind] || (item.type === 'book' ? 'Book' : 'Media')

/** The colour family of a card: books and their kin share one, and so on. Styled by data-family, so a new kind only needs a line here. */
export const kindFamily = ({ type, item }) => type === 'book' ? 'book' : type === 'video' ? 'video' : item.library_kind === 'podcasts' ? 'podcast' : 'audio'

const clock = seconds => {
  const total = Math.max(0, Math.round(seconds)), hours = Math.floor(total / 3600), minutes = Math.floor(total % 3600 / 60)
  return hours ? `${hours} h ${minutes} min` : `${Math.max(1, minutes)} min`
}

/** One list, newest activity first, of what is in progress across books, video and audio (songs are not "continued"). */
export function mergeJumpItems({ books = [], videos = [], audios = [] }, isLibraryVisible = () => true, limit = 8, perType = 4) {
  const entries = []
  for (const item of books) {
    if (item.updated_at && !item.finished && !item.dismissed && isLibraryVisible(item.library_id)) entries.push({ type: 'book', item, at: item.updated_at })
  }
  for (const item of videos) {
    const progress = item.progress
    if (progress && !progress.finished && !progress.dismissed && isLibraryVisible(item.library_id) && (item.stream_url || item.hls_url)) entries.push({ type: 'video', item, at: progress.updated_at || 0 })
  }
  for (const item of audios) {
    const progress = item.progress
    if (progress && !progress.finished && !progress.dismissed && item.library_kind !== 'music' && isLibraryVisible(item.library_id)) entries.push({ type: 'audio', item, at: progress.updated_at || 0 })
  }
  // No kind may crowd out the others: keep the newest few of each, then order them together.
  const taken = { book: 0, video: 0, audio: 0 }
  return entries.sort((a, b) => b.at - a.at).filter(entry => taken[entry.type]++ < perType).slice(0, limit)
}

/** How far along, in the words that fit the kind of thing it is. */
export function jumpDetail({ type, item }) {
  if (type === 'book' && item.status) return item.status === 'on_hold' ? 'On hold' : 'Dropped'
  if (type === 'book') return item.finished ? 'Finished' : `${Math.round((item.fraction || 0) * 100)}% read`
  const { position_seconds: position = 0, duration_seconds: duration = 0 } = item.progress
  return duration > position ? `${clock(duration - position)} left` : 'In progress'
}

export function jumpCardHTML(entry, escapeHTML) {
  const { type, item } = entry
  const title = item.title || 'Untitled'
  const who = type === 'book' ? (item.authors || []).join(', ') : item.artist || item.series || ''
  const art = type === 'book'
    ? `<img class="cover" decoding="async" data-src="${escapeHTML(item.cover_url || '')}" data-title="${escapeHTML(title)}" alt="">`
    : item.artwork_url ? `<img loading="lazy" decoding="async" src="${escapeHTML(item.artwork_url)}" alt="">` : ''
  const backdrop = art ? ` style="--art:url('${encodeURI(type === 'book' ? item.cover_url || '' : item.artwork_url).replaceAll("'", '%27').replaceAll('(', '%28').replaceAll(')', '%29')}')"` : ''
  const open = type === 'book'
    ? `<a class="jump-card" href="${escapeHTML(item.read_url)}" data-family="${kindFamily(entry)}"`
    : `<button type="button" class="jump-card" data-jump-type="${type}" data-library="${escapeHTML(item.library_id)}" data-item="${escapeHTML(item.id)}" data-family="${kindFamily(entry)}"`
  const close = type === 'book' ? 'a' : 'button'
  return `${open} data-kind="${escapeHTML(item.library_kind || type)}"><span class="jump-art"${backdrop}>${art}<span class="jump-tag" role="img" aria-label="${escapeHTML(kindLabel(item))}" title="${escapeHTML(kindLabel(item))}">${kindIcon(item)}${type === 'book' && item.read_along ? `<span class="jump-tag-audio" title="Has its own recording" role="img" aria-label="Has its own recording">${headphones}</span>` : ''}</span><span class="jump-go${type === 'book' ? ' is-open' : ''}" aria-hidden="true"><svg viewBox="0 0 24 24">${type === 'book' ? BOOK : PLAY}</svg></span></span><strong>${escapeHTML(title)}</strong><small>${escapeHTML([who, jumpDetail(entry)].filter(Boolean).join(' · '))}</small></${close}>`
}

/** How to hide (or bring back) one in-progress item: each kind has its own endpoint. */
export function dismissRequest(type, item, dismissed) {
  const where = `${encodeURIComponent(item.library_id)}/${encodeURIComponent(item.id)}`
  if (type === 'book') return { url: `/api/reading/${where}/${dismissed ? 'dismiss' : 'show'}`, options: { method: 'POST' } }
  return { url: `/api/${type === 'video' ? 'video' : 'audio'}-progress/${where}`, options: { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ dismissed }) } }
}

/** A card plus the small button that takes it off the row. */
export function jumpItemHTML(entry, escapeHTML) {
  const title = escapeHTML(entry.item.title || 'Untitled')
  return `<article class="jump-item">${jumpCardHTML(entry, escapeHTML)}<button type="button" class="jump-dismiss" data-jump-dismiss data-jump-type="${entry.type}" data-library="${escapeHTML(entry.item.library_id)}" data-item="${escapeHTML(entry.item.id)}" data-title="${title}" aria-label="Remove ${title} from Jump back in" title="Remove"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18"/></svg></button></article>`
}

/** The row on Home that mixes everything in progress. Opening a video or audio card presses the matching card in the lanes below, which already know how to start it. */
export function createJumpBackIn({ document, $, escapeHTML, requestJSON, isLibraryVisible, releaseCovers, installCoverFallbacks }) {
  let request = 0, undoTimer
  let shown = new Map()
  async function load() {
    const mine = ++request
    const section = $('#jump-rail'), track = $('#jump-track')
    if (!section || !track) return
    const get = url => requestJSON(url).then(result => (Array.isArray(result?.data) ? result.data : []), () => [])
    const [books, videos, audios] = await Promise.all([
      get('/api/reading?limit=6'), get('/api/video-progress'), get('/api/audio-progress'),
    ])
    if (mine !== request) return
    const entries = mergeJumpItems({ books, videos, audios }, isLibraryVisible)
    section.hidden = entries.length < 1
    const empty = $('#dashboard-empty')
    if (empty) empty.hidden = !section.hidden
    releaseCovers(track)
    track.innerHTML = section.hidden ? '' : entries.map(entry => jumpItemHTML(entry, escapeHTML)).join('')
    installCoverFallbacks(track)
    shown = new Map(entries.map(entry => [`${entry.type}/${entry.item.library_id}/${entry.item.id}`, entry]))
  }

  async function dismiss(button) {
    const { jumpType, library, item, title } = button.dataset
    const entry = shown.get(`${jumpType}/${library}/${item}`)
    if (!entry) return
    const send = async dismissed => {
      const { url, options } = dismissRequest(jumpType, entry.item, dismissed)
      const response = await fetch(url, options)
      if (!response.ok) throw new Error(`HTTP ${response.status}`)
      await load()
    }
    button.disabled = true
    try {
      await send(true)
      const toast = $('#undo-toast')
      $('#undo-message').textContent = `Removed “${title}”`
      $('#undo-action').onclick = async () => { await send(false); toast.hidden = true }
      toast.hidden = false
      clearTimeout(undoTimer)
      undoTimer = setTimeout(() => { toast.hidden = true }, 8000)
    } catch { button.disabled = false }
  }
  document.addEventListener('click', event => {
    const remove = event.target.closest?.('[data-jump-dismiss]')
    if (remove) { void dismiss(remove); return }
    const card = event.target.closest?.('.jump-card[data-jump-type]')
    if (!card) return
    const { library, item, jumpType } = card.dataset
    const match = `[data-library="${CSS.escape(library)}"][data-item="${CSS.escape(item)}"]`
    document.querySelector(jumpType === 'video' ? `.video-reading-item${match}` : `.audio-item${match} .audio-open`)?.click()
  })
  return { load }
}
