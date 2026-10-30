const LABELS = { books: 'Book', 'light-novels': 'Novel', novels: 'Novel', manga: 'Manga', comics: 'Comic', video: 'Video', anime: 'Anime', audiobooks: 'Audiobook', podcasts: 'Podcast' }

export const kindLabel = item => LABELS[item.library_kind] || (item.type === 'book' ? 'Book' : 'Media')

const clock = seconds => {
  const total = Math.max(0, Math.round(seconds)), hours = Math.floor(total / 3600), minutes = Math.floor(total % 3600 / 60)
  return hours ? `${hours} h ${minutes} min` : `${Math.max(1, minutes)} min`
}

/** One list, newest activity first, of what is in progress across books, video and audio (songs are not "continued"). */
export function mergeJumpItems({ books = [], videos = [], audios = [] }, isLibraryVisible = () => true, limit = 6, perType = 3) {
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
  if (type === 'book') return `${Math.round((item.fraction || 0) * 100)}% read`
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
    ? `<a class="jump-card" href="${escapeHTML(item.read_url)}"`
    : `<button type="button" class="jump-card" data-jump-type="${type}" data-library="${escapeHTML(item.library_id)}" data-item="${escapeHTML(item.id)}"`
  const close = type === 'book' ? 'a' : 'button'
  return `${open} data-kind="${escapeHTML(item.library_kind || type)}"><span class="jump-art"${backdrop}>${art}<span class="jump-tag">${escapeHTML(kindLabel(item))}</span><span class="jump-go" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="m8 5 11 7-11 7V5Z"/></svg></span></span><strong>${escapeHTML(title)}</strong><small>${escapeHTML([who, jumpDetail(entry)].filter(Boolean).join(' · '))}</small></${close}>`
}

/** The row on Home that mixes everything in progress. Opening a video or audio card presses the matching card in the lanes below, which already know how to start it. */
export function createJumpBackIn({ document, $, escapeHTML, requestJSON, isLibraryVisible, releaseCovers, installCoverFallbacks }) {
  let request = 0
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
    section.hidden = entries.length < 2
    releaseCovers(track)
    track.innerHTML = section.hidden ? '' : entries.map(entry => jumpCardHTML(entry, escapeHTML)).join('')
    installCoverFallbacks(track)
  }
  document.addEventListener('click', event => {
    const card = event.target.closest?.('.jump-card[data-jump-type]')
    if (!card) return
    const { library, item, jumpType } = card.dataset
    const match = `[data-library="${CSS.escape(library)}"][data-item="${CSS.escape(item)}"]`
    document.querySelector(jumpType === 'video' ? `.video-reading-item${match}` : `.audio-item${match} .audio-open`)?.click()
  })
  return { load }
}
