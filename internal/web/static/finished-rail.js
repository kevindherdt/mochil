/** Books you have finished, on Home under "Jump back in": a folded list that opens on demand, so Home stays about what is next. */
export function finishedBooks(books, isLibraryVisible = () => true, limit = 24) {
  return books.filter(item => item.finished && !item.dismissed && isLibraryVisible(item.library_id)).slice(0, limit)
}

export function finishedCardHTML(item, escapeHTML) {
  const title = escapeHTML(item.title || 'Untitled'), who = escapeHTML((item.authors || []).join(', '))
  return `<article class="finished-item"><a class="finished-card" href="${escapeHTML(item.read_url)}" aria-label="Read ${title} again"><span class="finished-art"><img class="cover" decoding="async" data-src="${escapeHTML(item.cover_url || '')}" data-title="${title}" alt=""></span><strong>${title}</strong>${who ? `<small>${who}</small>` : ''}</a><button type="button" class="finished-restore" data-library="${escapeHTML(item.library_id)}" data-book="${escapeHTML(item.id)}" aria-label="Move ${title} back to in progress">Restore</button></article>`
}

export function createFinishedRail({ document, $, escapeHTML, requestJSON, isLibraryVisible, releaseCovers, installCoverFallbacks }) {
  let request = 0
  async function load() {
    const mine = ++request
    const section = $('#finished-rail'), track = $('#finished-track')
    if (!section || !track) return
    const books = await requestJSON('/api/reading?finished=true&limit=100').then(result => (Array.isArray(result?.data) ? result.data : []), () => [])
    if (mine !== request) return
    const items = finishedBooks(books, isLibraryVisible)
    section.hidden = items.length < 1
    $('#finished-count').textContent = String(items.length)
    releaseCovers(track)
    track.innerHTML = items.map(item => finishedCardHTML(item, escapeHTML)).join('')
    installCoverFallbacks(track)
  }
  {
    document.addEventListener('click', async event => {
      const button = event.target.closest?.('.finished-restore')
      if (!button) return
      button.disabled = true
      const response = await fetch(`/api/reading/${encodeURIComponent(button.dataset.library)}/${encodeURIComponent(button.dataset.book)}/restore`, { method: 'POST' }).catch(() => null)
      if (response?.ok) await load(); else button.disabled = false
    })
  }
  return { load }
}
