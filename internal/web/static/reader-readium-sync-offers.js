import { readingFractionsEquivalent } from './reader-remote-position.js?v=3'

// The dialogs that offer a reading place another device saved, for the Readium
// reader. It mirrors the classic sync-offers module but navigates the Readium
// navigator through the adapter the reader hands it.
export function createReadiumSyncOffers({
  $, library, id, deviceID, readingSync, currentReaderPosition,
  resolvePosition, resolveServerAnchor, resolveKoReaderPosition,
  goToLocator, goToFraction,
  fetchImpl = fetch,
  documentRef = document,
  setTimeoutImpl = setTimeout,
}) {
  let syncCheckInFlight = false
  const readingEndpoint = `/api/reading/${encodeURIComponent(library)}/${encodeURIComponent(id)}`
  const syncEndpoint = `/api/books/${encodeURIComponent(library)}/${encodeURIComponent(id)}/sync`

  // A small note at the bottom with one way back, for a jump nobody asked for.
  function announce(message, undo) {
    documentRef.querySelector?.('.sync-toast')?.remove()
    const toast = Object.assign(documentRef.createElement('div'), { className: 'sync-toast' })
    toast.setAttribute('role', 'status')
    const text = documentRef.createElement('span')
    text.textContent = message
    toast.append?.(text)
    const back = Object.assign(documentRef.createElement('button'), { type: 'button', textContent: 'Stay here' })
    back.onclick = () => { toast.remove?.(); undo() }
    toast.append?.(back)
    documentRef.body.append?.(toast)
    setTimeoutImpl(() => toast.remove?.(), 12000)?.unref?.()
  }

  // Goes back to where this device was before a position was followed, and keeps it.
  async function stayAt(previous) {
    readingSync.applyingRemote = true
    try {
      const resolved = previous ? await resolvePosition(previous).catch(() => null) : null
      if (resolved?.locator) await goToLocator(resolved.locator)
      else if (Number.isFinite(Number(previous?.fraction))) await goToFraction(Number(previous.fraction))
    } finally { readingSync.applyingRemote = false }
    await $('#sync-stay').onclick?.()
  }

  async function offerKoSyncPosition(serverPosition, { auto = false } = {}) {
    const dialog = $('#sync-position')
    if (dialog.open) return
    const response = await fetchImpl(syncEndpoint)
    if (!response.ok || response.status === 202) return
    const sync = await response.json()
    const remote = sync.remote || sync.candidate
    if (!remote || remote.device_id === deviceID || !Number.isFinite(remote.percentage)) return
    if (serverPosition?.kosync_seen_at && remote.timestamp <= serverPosition.kosync_seen_at) return
    // Following without asking is only right when the other device really is ahead in time.
    if (auto && Number(serverPosition?.updated_at) >= remote.timestamp * 1000) return
    const resolved = await resolveServerAnchor(serverPosition).catch(() => null)
      || await resolveKoReaderPosition(remote).catch(() => null)
    const markSeen = async accepted => {
      const seen = await fetchImpl(`${readingEndpoint}/kosync-seen`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ timestamp: remote.timestamp, ...accepted }),
      })
      if (seen.ok) readingSync.revision = (await seen.json()).revision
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
        const linked = await fetchImpl(`${readingEndpoint}/kosync-link`, {
          method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ document: remote.document }),
        })
        if (linked.ok) readingSync.revision = (await linked.json()).revision
      }
      let accepted = null
      readingSync.applyingRemote = true
      try {
        if (resolved?.locator) await goToLocator(resolved.locator)
        else await goToFraction(Number(remote.percentage) || 0)
        const place = currentReaderPosition()
        if (place?.fraction != null) accepted = { cfi: place.cfi || '', fraction: place.fraction, web_anchor: readingSync.latestAnchor }
      } finally {
        readingSync.applyingRemote = false
      }
      await markSeen(accepted)
      if (accepted) readingSync.acceptRemote(accepted, 'Synced from KOReader')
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
    // Opening a book follows the other device without asking; there is always a way back.
    if (auto && !needsLink) {
      const previous = currentReaderPosition()
      await $('#sync-open').onclick()
      announce(`Continued from ${remote.device || 'KOReader'}`, () => stayAt(previous))
      return
    }
    dialog.showModal()
  }

  async function goToServerPosition(position) {
    const resolved = await resolvePosition(position).catch(() => null)
    if (resolved?.locator) await goToLocator(resolved.locator)
    else await goToFraction(Number(position?.fraction) || 0)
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
      try {
        await goToServerPosition(position)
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
    if (syncCheckInFlight || readingSync.applyingRemote || $('#sync-position').open || documentRef.visibilityState !== 'visible') return false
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

// "Check for updates" in the settings dialog: one check, then tell the reader
// whether there was nothing new or the check failed.
export async function runReaderSyncCheck({ button, status, checkForRemotePosition, setTimeoutImpl = setTimeout }) {
  if (button.disabled) return
  const original = button.textContent
  button.disabled = true
  button.textContent = 'Checking…'
  if (status) status.textContent = ''
  try {
    const offered = await checkForRemotePosition()
    if (!offered) {
      button.textContent = 'Already up to date'
      if (status) status.textContent = 'Already up to date'
    }
  } catch {
    button.textContent = 'Could not check'
    if (status) status.textContent = 'Could not check'
  }
  setTimeoutImpl(() => { button.textContent = original; button.disabled = false }, 1800)
}
