import { fixedLayoutPage, readingFractionsEquivalent } from '/assets/reader-remote-position.js?v=2'

// The dialogs that offer a position another device saved: the server's own
// position, or one KOReader pushed through KOSync. The reader decides nothing
// here; it only hands over what it can do (go to a place, say where it is).
export function createReaderSyncOffers({ $, view, library, id, deviceID, readingSync, resolveTextAnchor, resolveKoReaderPosition, currentReaderPosition, fixedLayoutKind, pageCount }) {
  let syncCheckInFlight = false

  async function offerKoSyncPosition(serverPosition) {
    const dialog = $('#sync-position')
    if (dialog.open) return
    const response = await fetch(`/api/books/${encodeURIComponent(library)}/${encodeURIComponent(id)}/sync`)
    if (!response.ok || response.status === 202) return
    const sync = await response.json()
    const remote = sync.remote || sync.candidate
    if (!remote || remote.device_id === deviceID || !Number.isFinite(remote.percentage)) return
    if (serverPosition?.kosync_seen_at && remote.timestamp <= serverPosition.kosync_seen_at) return
    const resolved = await resolveTextAnchor(serverPosition?.web_anchor) || await resolveKoReaderPosition(remote.progress)
    const markSeen = async accepted => {
      const response = await fetch(`/api/reading/${encodeURIComponent(library)}/${encodeURIComponent(id)}/kosync-seen`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ timestamp: remote.timestamp, ...accepted }),
      })
      if (response.ok) readingSync.revision = (await response.json()).revision
    }
    const needsLink = !sync.remote && Boolean(sync.candidate)
    const location = resolved?.accuracy === 'text' ? 'the matching text in the book'
      : resolved?.accuracy === 'exact' ? 'an exact EPUB location'
      : resolved?.accuracy === 'chapter' ? 'the start of the matching EPUB section'
        : `approximately ${Math.round(remote.percentage * 100)}%`
    $('#sync-detail').textContent = needsLink
      ? `${remote.device || 'KOReader'} recently pushed ${location} for a renamed or different file. Is this the same book?`
      : `${remote.device || 'KOReader'} has ${location}.`
    $('#sync-open').textContent = needsLink ? 'Link and go there' : 'Go there'
    $('#sync-open').onclick = async () => {
      dialog.close()
      if (needsLink) {
        const linked = await fetch(`/api/reading/${encodeURIComponent(library)}/${encodeURIComponent(id)}/kosync-link`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ document: remote.document }) })
        if (linked.ok) readingSync.revision = (await linked.json()).revision
      }
      readingSync.applyingRemote = true
      const relocated = new Promise(resolve => {
        const timeout = setTimeout(resolve, 1500)
        view.addEventListener('relocate', () => { clearTimeout(timeout); resolve() }, { once: true })
      })
      if (resolved) await view.goTo(resolved.cfi)
      else await view.goToFraction(remote.percentage)
      await relocated
      const accepted = view.lastLocation?.fraction != null
        ? { cfi: view.lastLocation.cfi || '', fraction: view.lastLocation.fraction, web_anchor: readingSync.latestAnchor }
        : null
      readingSync.applyingRemote = false
      await markSeen(accepted)
      if (accepted) {
        readingSync.acceptRemote(accepted, 'Synced from KOReader')
      }
    }
    $('#sync-stay').onclick = async () => {
      dialog.close()
      await markSeen(null)
      const position = currentReaderPosition()
      if (position) {
        readingSync.claimLocal(position)
        readingSync.save(position).catch(() => {})
      }
    }
    dialog.showModal()
  }

  async function goToServerPosition(position) {
    const page = fixedLayoutPage(position, fixedLayoutKind(), pageCount())
    const anchored = await resolveTextAnchor(position?.web_anchor)
    if (page != null) await view.goTo(page)
    else if (anchored?.cfi) await view.goTo(anchored.cfi)
    else if (position?.cfi) await view.goTo(position.cfi)
    else await view.goToFraction(Number(position?.fraction) || 0)
  }

  async function offerServerPosition(position, previousRevision) {
    if (!position || Number(position.revision) <= previousRevision || !Number.isFinite(Number(position.fraction))) return false
    const current = currentReaderPosition()
    if (current && readingFractionsEquivalent(current.fraction, position.fraction)) {
      readingSync.acceptRemote(current, 'Synced')
      return false
    }
    const dialog = $('#sync-position')
    const source = position.device_name || (position.device_id === deviceID ? 'Another tab' : 'Another device')
    $('#sync-detail').textContent = `${source} is at ${Math.round(Number(position.fraction) * 100)}%.`
    $('#sync-open').textContent = 'Go there'
    $('#sync-open').onclick = async () => {
      dialog.close()
      readingSync.applyingRemote = true
      const relocated = new Promise(resolve => {
        const timeout = setTimeout(resolve, 1500)
        view.addEventListener('relocate', () => { clearTimeout(timeout); resolve() }, { once: true })
      })
      try {
        await goToServerPosition(position)
        await relocated
        const accepted = currentReaderPosition()
        if (accepted) readingSync.acceptRemote(accepted, 'Synced from another device')
      } finally {
        readingSync.applyingRemote = false
      }
    }
    $('#sync-stay').onclick = () => {
      dialog.close()
      const local = currentReaderPosition()
      if (local) {
        readingSync.claimLocal(local)
        readingSync.save(local).catch(() => {})
      }
    }
    dialog.showModal()
    return true
  }

  async function checkForRemotePosition() {
    if (syncCheckInFlight || readingSync.applyingRemote || $('#sync-position').open || document.visibilityState !== 'visible') return false
    syncCheckInFlight = true
    try {
      const previousRevision = readingSync.revision
      const serverPosition = await readingSync.load().catch(() => null)
      const offeredServerPosition = await offerServerPosition(serverPosition, previousRevision)
      if (!offeredServerPosition) await offerKoSyncPosition(serverPosition)
      return $('#sync-position').open
    } finally {
      syncCheckInFlight = false
    }
  }


  return { goToServerPosition, checkForRemotePosition, offerKoSyncPosition }
}
