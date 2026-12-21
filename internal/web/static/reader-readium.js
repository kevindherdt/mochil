// The reader opens EPUB and CBZ books through the Readium navigator and a Web
// Publication manifest the server builds from the archive.
import { createReaderTiming } from '/assets/reader-timing.js?v=1'
import { createReaderPositionSync } from '/assets/reader-position-sync.js?v=5'
import { selectInitialReadingPosition } from '/assets/reader-remote-position.js?v=3'
import { anchorFromFrame, findTextRatio, positionFromLocator, resolveKoReaderLocator, resolveRemotePosition } from '/assets/readium-sync.js?v=3'
import { createReadAlong, loadReadAlong } from '/assets/read-along.js?v=11'
import { mountReadiumNarration } from '/assets/readium-narration.js?v=14'
import { createReadiumContents } from '/assets/reader-readium-contents.js?v=1'
import { tapAction, savedTapZones } from '/assets/tap-zones.js?v=2'
import { applyMotion } from '/assets/motion-preference.js?v=1'
import { loadReaderSettings, saveReaderSettings, readiumPreferences } from '/assets/reader-settings.js?v=5'
import { createCustomFontManager, observeFontFrames, restoreFontSelection, removeSelectedFont, createFontSelectionActions } from '/assets/readium-custom-fonts.js?v=2'
import { createReaderPositionHistory } from '/assets/reader-position-history.js?v=2'
import { createReadiumSyncOffers, runReaderSyncCheck } from '/assets/reader-readium-sync-offers.js?v=1'
import { EpubNavigator, Manifest, Publication, HttpFetcher, Locator } from '/assets/vendor/readium/readium.js?v=2'
import { railOverflow } from '/assets/destination-rail.js?v=4'

const $ = selector => document.querySelector(selector)
const [, library, id] = location.pathname.split('/').filter(Boolean)
const base = `${location.origin}/api/readium/${encodeURIComponent(library)}/${encodeURIComponent(id)}/`
const positionKey = `mochil-readium-position:${library}:${id}`
const deviceKey = 'mochil-device-id'
const randomDeviceID = () => crypto.randomUUID?.() || Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')
const deviceID = (() => { try { return localStorage.getItem(deviceKey) || randomDeviceID() } catch { return randomDeviceID() } })()
try { localStorage.setItem(deviceKey, deviceID) } catch {}
const deviceName = globalThis.navigator.userAgentData?.platform || globalThis.navigator.platform || 'Web reader'
const positionStore = {
  load() { try { return JSON.parse(localStorage.getItem(positionKey) || 'null') } catch { return null } },
  save(position, extra = {}) { try { localStorage.setItem(positionKey, JSON.stringify({ ...position, updatedAt: Math.floor(Date.now() / 1000), deviceID, pending: true, ...extra })) } catch {} },
  markConflicted() { const current = this.load(); if (current) try { localStorage.setItem(positionKey, JSON.stringify({ ...current, conflicted: true })) } catch {} },
  markSynced(position) {
    const current = this.load()
    if (current && Math.abs(Number(current.fraction) - Number(position?.fraction)) < 1e-9) {
      try { localStorage.setItem(positionKey, JSON.stringify({ ...current, pending: false })) } catch {}
    }
  },
}
let syncStatus = ''
let lastPercent = ''
const renderLocation = (state) => {
  if (state) syncStatus = state
  $('#location').textContent = [lastPercent, syncStatus].filter(Boolean).join(' · ')
}
const sync = createReaderPositionSync({
  endpoint: `/api/reading/${encodeURIComponent(library)}/${encodeURIComponent(id)}`,
  deviceID, deviceName, positionStore,
  renderStatus: status => { syncStatus = status; renderLocation() },
})
sync.start()


const savedTheme = (() => { try { return localStorage.getItem('mochil-theme-mode') || localStorage.getItem('mochil-theme') || localStorage.getItem('opdshelf-theme') || 'system' } catch { return 'system' } })()
const theme = savedTheme === 'system' ? (matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark') : savedTheme
document.documentElement.dataset.theme = theme
try { applyMotion(document.documentElement, localStorage) } catch { /* storage can be blocked; animations then stay on */ }


const timing = new URLSearchParams(location.search).get('debug') ? createReaderTiming({ document }) : null
let lastHref = ''
// A readable measure and some air at the page edges; wide windows get a spread only when it stays comfortable.
const readerSettings = loadReaderSettings(localStorage)
const customFonts = createCustomFontManager()
let fontError = ''
try { await restoreFontSelection(readerSettings, customFonts) } catch { fontError = 'Custom fonts are unavailable. Your saved selection is preserved; reload to retry.' }
let navigator
let readAlong
let narration
let bookSearch

function handleKey(event) {
  if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || document.querySelector('dialog[open]') || event.target?.closest?.('input, select, textarea, button, [contenteditable]:not([contenteditable="false"]), [role="textbox"]')) return
  if (event.key === 'ArrowRight' || event.key === 'PageDown') step(1)
  else if (event.key === 'ArrowLeft' || event.key === 'PageUp') step(-1)
  else if (event.key === 'Escape' && !document.querySelector('dialog[open]')) $('#reader-back').click()
}

// EPUB and CBZ are the only books the browser reader opens. Any other format,
// or any book the navigator cannot render, stops on a plain message with a way
// to download it — never a redirect.
function fail(message) {
  console.warn('Readium reader could not open this book:', message)
  $('#loading strong').textContent = 'This book cannot be opened in the browser reader'
  $('#loading-detail').textContent = 'You can download it from the book page instead.'
}

function showProgress(locator) {
  const fraction = locator?.locations?.totalProgression
  if (!Number.isFinite(fraction)) return
  const value = Math.min(1, Math.max(0, fraction))
  document.documentElement.style.setProperty('--progress', String(value))
  lastPercent = `${Math.round(value * 100)}%`
  renderLocation()
  const seek = $('#seek')
  if (document.activeElement !== seek) seek.value = String(Math.round(value * 1000))
}

// Chapters pull in their stylesheets and fonts one round trip at a time. Fetching
// them once, quietly, after the first page shows keeps later chapter changes fast.
function prefetchBookParts(publication) {
  const wanted = (publication.manifest.resources?.items ?? [])
    .filter(link => /^text\/css|font\//.test(link.type || '') || /\.(css|woff2?|ttf|otf)$/i.test(link.href))
    .slice(0, 24)
  const run = () => { for (const link of wanted) fetch(base + link.href, { credentials: 'same-origin', priority: 'low' }).catch(() => {}) }
  ;(window.requestIdleCallback || (callback => setTimeout(callback, 800)))(run)
}

// Readium preloads neighbouring chapters only a page or two before a chapter ends,
// which is too late on a slow link. Warm the HTTP cache with the next chapters and
// the stylesheets, images and fonts they use as soon as a chapter is reached.
const warmed = new Set()
const warmAhead = 2
async function warm(url, depth = 0) {
  if (warmed.has(url) || warmed.size > 400) return
  warmed.add(url)
  try {
    const response = await fetch(url, { credentials: 'same-origin', priority: 'low' })
    if (!response.ok || depth > 0 || !/html/.test(response.headers.get('Content-Type') || '')) return
    const html = await response.text()
    const found = new Set()
    for (const match of html.matchAll(/(?:src|href)\s*=\s*["']([^"'#]+\.(?:css|jpe?g|png|gif|webp|svg|woff2?|ttf|otf))["']/gi)) found.add(match[1])
    for (const reference of [...found].slice(0, 30)) warm(new URL(reference, url).href, depth + 1)
  } catch {}
}
function warmChaptersAfter(publication, locator) {
  if (new URLSearchParams(location.search).get('warm') === '0') return
  const order = publication.readingOrder.items
  const index = order.findIndex(link => link.href === locator.href.split('#')[0])
  if (index < 0) return
  for (const link of order.slice(index + 1, index + 1 + warmAhead)) warm(new URL(link.href, base).href)
}

let wakeTimer
function wake() {
  document.body.classList.add('controls-visible')
  clearTimeout(wakeTimer)
  wakeTimer = setTimeout(() => document.body.classList.remove('controls-visible'), 2400)
}

let tapZones = savedTapZones(localStorage)
function pointerZone(point) {
  const width = (navigator._cframes?.[0]?.window?.innerWidth || window.innerWidth) * window.devicePixelRatio
  const action = tapAction(tapZones, point.x, width, navigator.readingProgression === 'rtl')
  if (action === 'menu') document.body.classList.toggle('controls-visible')
  else step(action === 'forward' ? 1 : -1)
  return true
}
const step = (direction) => new Promise(resolve => { timing?.begin(direction > 0 ? 'next page' : 'previous page'); (direction > 0 ? navigator.goForward : navigator.goBackward).call(navigator, true, resolve) })

function applyPreferences() {
  return navigator.submitPreferences(readiumPreferences(readerSettings, theme))
}

try {
  const response = await fetch(base + 'manifest.json', { credentials: 'same-origin' })
  if (!response.ok) throw new Error(response.status === 422 ? 'This book could not be read.' : `The server returned ${response.status}.`)
  const json = await response.json()
  const manifest = Manifest.deserialize(json)
  if (!manifest) throw new Error('The book manifest is invalid.')
  manifest.setSelfLink?.(base + 'manifest.json')
  const publication = new Publication({ manifest, fetcher: new HttpFetcher(undefined, base) })
  $('#title').textContent = manifest.metadata?.title?.getTranslation?.('en') || json.metadata?.title || 'Mochil'
  document.title = `${$('#title').textContent} · Mochil`

  const positions = await publication.positionsFromManifest()
  const order = publication.readingOrder.items.map(link => ({ href: link.href, type: link.type }))
  const plainPositions = positions.map(position => position.serialize())
  const parseLocator = encoded => { try { return Locator.deserialize(JSON.parse(encoded)) } catch { return undefined } }

  // Start from whichever is newer, this browser or the server, like the other readers.
  const local = positionStore.load()
  const serverPosition = await sync.load().catch(() => null)
  const choice = selectInitialReadingPosition(local, serverPosition)
  let initial = parseLocator(local?.locators?.readium) ?? parseLocator(JSON.stringify(local))
  let resumed = choice.source
  const findText = async (href, anchor) => {
    const response = await fetch(new URL(href, base).href, { credentials: 'same-origin' })
    if (!response.ok) return null
    const text = await response.text()
    return findTextRatio(new DOMParser().parseFromString(text, 'text/html'), anchor)
  }
  if (choice.source === 'remote') {
    const found = await resolveRemotePosition({
      remote: choice.position, readingOrder: order, positions: plainPositions, findText,
    }).catch(() => null)
    const locator = found && Locator.deserialize(found.locator)
    if (locator) initial = locator
    else resumed = 'local'
  }
  let ready = false
  const spineIndexOf = href => order.findIndex(link => link.href === href.split('#')[0])

  const reportFontError = error => {
    console.warn('Custom font installation failed:', error)
    fontError = 'A custom font could not be installed in a chapter.'
    const status = $('#reading-font-status')
    if (status) status.textContent = fontError
  }
  const stopFontFrames = observeFontFrames($('#readium-host'), customFonts, reportFontError)
  addEventListener('pagehide', event => { if (!event.persisted) stopFontFrames() })
  let positionWaiters = []
  const waitForPositionChange = () => new Promise(resolve => {
    let settled = false
    const done = () => {
      if (settled) return
      settled = true
      clearTimeout(timer)
      positionWaiters = positionWaiters.filter(wait => wait !== done)
      resolve()
    }
    const timer = setTimeout(done, 1500)
    positionWaiters.push(done)
  })
  navigator = new EpubNavigator($('#readium-host'), publication, {
    frameLoaded(frameWindow) {
      // Pointer movement inside the chapter frame never reaches this document.
      try {
        frameWindow.document.addEventListener('pointermove', wake, { passive: true })
        frameWindow.document.addEventListener('keydown', handleKey)
        bookSearch?.attachDocument(frameWindow.document)
        frameWindow.document.addEventListener('pointerdown', () => timing?.begin('tap'), { passive: true })
        readAlong?.frameLoaded(frameWindow)
        narration?.frameLoaded(frameWindow)
        timing?.add(`frame ready ${frameWindow.document.body?.innerText.length ?? 0} chars`)
      } catch {}
    },
    positionChanged(locator) {
      showProgress(locator)
      timing?.land(locator.href !== lastHref ? 'new chapter' : '')
      lastHref = locator.href
      warmChaptersAfter(publication, locator)
      if (ready) {
        const position = positionFromLocator(locator)
        if (position) {
          const index = spineIndexOf(locator.href)
          if (index >= 0 && !locator.href.startsWith('_bobo/')) {
            try { sync.latestAnchor = anchorFromFrame(navigator._cframes?.[0]?.window, index, position.fraction) } catch {}
          }
          if (sync.applyingRemote) sync.acceptRemote(position)
          else sync.schedule(position)
        }
      }
      const waiters = positionWaiters
      positionWaiters = []
      for (const done of waiters) done()
    },
    // A tap or mouse click turns the page by the chosen zones; the navigator is told it was handled so it does not also page.
    tap: pointerZone,
    click: pointerZone,
    miscPointer(count) { if (count === 1) document.body.classList.toggle('controls-visible') },
    zoom() {}, scroll() {}, customEvent() {}, handleLocator: () => false,
    textSelected() {}, contentProtection() {}, contextMenu() {}, viewportChanged() {}, timelineItemChanged() {},
  }, positions, initial, { preferences: readiumPreferences(readerSettings, theme), defaults: {} })
  if ((await navigator.load()) === false) throw new Error('The first page could not be displayed.')
  $('#loading').hidden = true
  const currentReaderPosition = () => positionFromLocator(navigator.currentLocator)
  const resolveReadiumPosition = async position => position
    ? resolveRemotePosition({ remote: position, readingOrder: order, positions: plainPositions, findText }).catch(() => null)
    : null
  const resolveServerAnchor = position => {
    if (!position || (!position.locators?.readium && !position.web_anchor)) return Promise.resolve(null)
    return resolveReadiumPosition(position)
  }
  const resolveKoReaderPosition = async remotePosition => {
    const chapter = resolveKoReaderLocator(remotePosition, order, plainPositions)
    if (chapter) return chapter
    return resolveReadiumPosition({ fraction: Number(remotePosition?.percentage) })
  }
  const toLocator = value => {
    if (!value) return null
    try { return value instanceof Locator ? value : Locator.deserialize(value) } catch { return null }
  }
  const goToLocator = locator => {
    const target = toLocator(locator)
    if (!target) return Promise.resolve(false)
    const moved = waitForPositionChange()
    return new Promise(resolve => {
      navigator.go(target, false, ok => {
        if (!ok) return resolve(false)
        moved.then(() => resolve(true))
      })
    })
  }
  const goToFraction = async fraction => {
    const found = await resolveReadiumPosition({ fraction: Number(fraction) || 0 })
    if (found?.locator) return goToLocator(found.locator)
    return false
  }
  const syncOffers = createReadiumSyncOffers({
    $, library, id, deviceID, readingSync: sync, currentReaderPosition,
    resolvePosition: resolveReadiumPosition,
    resolveServerAnchor,
    resolveKoReaderPosition,
    goToLocator,
    goToFraction,
  })
  const positionHistory = createReaderPositionHistory({
    $, endpoint: `/api/reading/${encodeURIComponent(library)}/${encodeURIComponent(id)}`,
    deviceID, readingSync: sync, goToPosition: syncOffers.goToServerPosition,
    currentPosition: currentReaderPosition, renderLocation,
    closeSettings: () => $('#reader-settings').close(),
  })
  prefetchBookParts(publication)
  loadReadAlong(base + 'overlay.json').then(clips => {
    if (!clips) {
      // Books without recorded narration can be read by the server's voice instead.
      mountReadiumNarration({ $, navigator, order, step, Locator, publication, title: () => $('#title').textContent }).then(mounted => { narration = mounted; if (mounted) try { mounted.frameLoaded(navigator._cframes?.[0]?.window) } catch {} }).catch(() => {})
      return
    }
    readAlong = createReadAlong({
      clips, base, order: order.map(link => link.href), button: $('#read-along'), speedButton: $('#read-along-speed'),
      currentFrame: () => navigator._cframes?.[0]?.window,
      currentHref: () => navigator.currentLocator?.href ?? '',
      title: () => $('#title').textContent,
      goTo: target => new Promise(resolve => {
        const [href, fragment] = target.split('#')
        const locator = Locator.deserialize({ href, type: order.find(link => link.href === href)?.type || 'application/xhtml+xml', locations: { fragments: [fragment], progression: 0 } })
        navigator.go(locator, false, resolve)
      }),
    })
    window.__readAlong = readAlong
  })
  showProgress(navigator.currentLocator)
  ready = true
  {
    const position = positionFromLocator(navigator.currentLocator)
    if (position && resumed === 'remote') sync.acceptRemote(position, 'Synced')
    else if (position && resumed === 'local') sync.schedule(position)
  }
  // Opening a book follows a newer KOReader position without asking; there is always a way back.
  syncOffers.offerKoSyncPosition(serverPosition, { auto: true }).catch(() => { sync.applyingRemote = false })
  const remotePositionPoll = setInterval(() => syncOffers.checkForRemotePosition().catch(() => {}), 30000)
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') syncOffers.checkForRemotePosition().catch(() => {})
  })
  addEventListener('pagehide', () => clearInterval(remotePositionPoll))
  const leave = async event => {
    event?.preventDefault()
    sync.cancelScheduled()
    const position = sync.latestPosition
    if (position) await Promise.race([sync.save(position, true).catch(() => {}), new Promise(resolve => setTimeout(resolve, 1500))])
    // Opened from /next (BookDetailScreen passes ?return=<path>) goes back there instead of the legacy
    // root — otherwise every book read from the rewrite dropped the reader back into the old UI (22 Nov 2026).
    // Only ever a same-origin relative path: reject anything that isn't "/..." to close an open-redirect.
    const back = new URLSearchParams(location.search).get('return')
    const target = back && back.startsWith('/') && !back.startsWith('//') ? back : '/'
    // Prefer a real browser-back navigation over `location.href`: the Read link is a normal same-origin link
    // click, so the reader always sits exactly one history entry above wherever it was opened from. Forcing a
    // fresh `location.href` navigation here pushed a SECOND copy of that page on top of the stack instead of
    // consuming the existing one, so the very next back press (reader -> detail -> series/author/library) landed
    // back on the duplicate entry, i.e. back inside the reader again (reported 22 Nov 2026). `history.back()`
    // has no such duplicate, so the next press continues on up as expected.
    // Can't use `document.referrer` to tell "did we really arrive via a link" apart from "opened directly" —
    // this server sends `Referrer-Policy: no-referrer` on every response (session_auth.go), so the browser
    // never populates it here even for a same-origin, same-tab click; confirmed live, not a guess. `history
    // .length > 1` is the only signal left, and it is actually fine on its own: it just means "there is
    // something to go back to", which is exactly when going back is the right thing to do anyway.
    if (history.length > 1) {
      history.back()
    } else {
      location.href = target
    }
  }
  $('#reader-back').addEventListener('click', leave)
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden' && sync.latestPosition) { sync.cancelScheduled(); sync.save(sync.latestPosition, true).catch(() => {}) }
  })

  $('#prev').onclick = () => step(-1)
  $('#next').onclick = () => step(1)
  $('#fullscreen').onclick = () => document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen()
  const tapSelect = $('#tap-zones-select')
  tapSelect.value = tapZones
  tapSelect.onchange = () => {
    tapZones = tapSelect.value
    try { localStorage.setItem('mochil-tap-zones', tapZones) } catch { /* not remembered */ }
  }
  const readout = $('#size-readout')
  const resize = delta => {
    readerSettings.fontSize = Math.min(2.4, Math.max(0.7, +(readerSettings.fontSize + delta).toFixed(2)))
    saveReaderSettings(localStorage, readerSettings)
    readout.textContent = `${Math.round(readerSettings.fontSize * 100)}%`
    applyPreferences()
  }
  readout.textContent = `${Math.round(readerSettings.fontSize * 100)}%`
  const fontActions = createFontSelectionActions(readerSettings, customFonts)
  const fontSelect = $('#reading-font')
  const fontRemove = $('#reading-font-remove')
  const fontStatus = $('#reading-font-status')
  const updateFontOptions = () => {
    fontSelect.querySelectorAll('[data-custom-font]').forEach(option => option.remove())
    for (const font of customFonts.list()) {
      const option = document.createElement('option')
      option.value = font.id
      option.textContent = font.name
      option.dataset.customFont = 'true'
      fontSelect.append(option)
    }
    fontSelect.value = readerSettings.fontFamily
    fontRemove.disabled = !customFonts.list().some(font => font.id === fontSelect.value)
  }
  customFonts.onchange = () => {
    if (readerSettings.fontFamily.startsWith('BoboFont') && !customFonts.list().some(font => font.id === readerSettings.fontFamily)) {
      fontActions.select('')
      saveReaderSettings(localStorage, readerSettings)
      applyPreferences()
    }
    updateFontOptions()
  }
  customFonts.onerror = () => { fontStatus.textContent = 'Could not refresh custom fonts. Reload to retry.' }
  addEventListener('pagehide', event => { if (!event.persisted) customFonts.close() })
  updateFontOptions()
  if (fontError) fontStatus.textContent = fontError
  $('#reading-font-upload').onchange = async event => {
    const file = event.target.files?.[0]
    if (!file) return
    try {
      await fontActions.upload(file)
      updateFontOptions()
      saveReaderSettings(localStorage, readerSettings)
      applyPreferences()
      fontStatus.textContent = 'Font added to this browser.'
    } catch (error) { fontStatus.textContent = error.message || 'Could not add font.' }
    event.target.value = ''
  }
  fontRemove.onclick = async () => {
    fontActions.invalidate()
    try {
      await removeSelectedFont(readerSettings, customFonts)
      updateFontOptions()
      saveReaderSettings(localStorage, readerSettings)
      applyPreferences()
      fontStatus.textContent = 'Font removed from this browser.'
    } catch (error) { fontStatus.textContent = error.message || 'Could not remove font.' }
  }
  for (const [id, key, numeric] of [
    ['reading-flow', 'flow', false], ['reading-font', 'fontFamily', false],
    ['reading-line-height', 'lineHeight', true], ['reading-margin', 'pageGutter', true], ['reading-columns', 'columnCount', true], ['reading-theme', 'theme', false],
  ]) {
    const field = $(`#${id}`)
    field.value = String(readerSettings[key])
    field.onchange = () => {
      if (key === 'fontFamily') fontActions.select(field.value)
      else readerSettings[key] = numeric ? Number(field.value) : field.value
      if (key === 'fontFamily') fontRemove.disabled = !customFonts.list().some(font => font.id === field.value)
      $('#reading-columns').disabled = readerSettings.flow === 'scrolled'
      saveReaderSettings(localStorage, readerSettings)
      applyPreferences()
    }
  }
  $('#reading-columns').disabled = readerSettings.flow === 'scrolled'
  $('#smaller').onclick = $('#size-down').onclick = () => resize(-0.1)
  $('#larger').onclick = $('#size-up').onclick = () => resize(0.1)
  // Settings dialog tabs: one former section is on screen at a time, remembered across opens.
  const rsTabs = [...document.querySelectorAll('#reader-settings [data-rs-tab]')]
  const rsPanels = [...document.querySelectorAll('#reader-settings [data-rs-panel]')]
  function selectRsTab(name) {
    for (const tab of rsTabs) {
      const active = tab.dataset.rsTab === name
      tab.setAttribute('aria-selected', String(active))
      tab.tabIndex = active ? 0 : -1
    }
    for (const panel of rsPanels) panel.hidden = panel.dataset.rsPanel !== name
    try { sessionStorage.setItem('mochil-reader-settings-tab', name) } catch { /* private mode */ }
  }
  for (const tab of rsTabs) {
    tab.onclick = () => selectRsTab(tab.dataset.rsTab)
    tab.addEventListener('keydown', event => {
      if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft') return
      event.preventDefault()
      const visible = rsTabs.filter(candidate => !candidate.hidden)
      const at = visible.indexOf(tab)
      const next = visible[(at + (event.key === 'ArrowRight' ? 1 : -1) + visible.length) % visible.length]
      next.focus()
      selectRsTab(next.dataset.rsTab)
    })
  }
  try {
    const remembered = sessionStorage.getItem('mochil-reader-settings-tab')
    if (remembered && rsTabs.some(tab => tab.dataset.rsTab === remembered && !tab.hidden)) selectRsTab(remembered)
  } catch { /* private mode */ }
  $('#settings-open').onclick = () => $('#reader-settings').showModal()
  $('#close-settings').onclick = () => $('#reader-settings').close()
  $('#sync-now').onclick = () => {
    $('#reader-settings').close()
    runReaderSyncCheck({
      button: $('#sync-now'), status: $('#sync-status'), checkForRemotePosition: syncOffers.checkForRemotePosition,
    })
  }
  $('#reading-history').onclick = () => {
    $('#reader-settings').close()
    positionHistory.open()
  }
  $('#close-history').onclick = () => $('#position-history').close()
  $('#restore-cancel').onclick = () => $('#restore-position').close()
  $('#mark-finished').onclick = async () => {
    const response = await fetch(`/api/reading/${encodeURIComponent(library)}/${encodeURIComponent(id)}/finish`, { method: 'POST' })
    if (response.ok) await leave()
  }
  // The tab row can be wider than the dialog on mobile (e.g. 390px), hiding
  // tabs like "Read aloud" off screen with no clue they're reachable by
  // scrolling. Fade the edges, same pattern as the A-Z jump bar and
  // destination rail. A ResizeObserver also catches the narration tab
  // appearing later (it starts hidden) and the dialog's own open transition.
  const rsTabsList = $('#reader-settings .rs-tabs')
  if (rsTabsList) {
    const updateTabOverflow = () => {
      const overflow = railOverflow(rsTabsList.scrollLeft, rsTabsList.clientWidth, rsTabsList.scrollWidth)
      rsTabsList.classList.toggle('has-tabs-before', overflow.before)
      rsTabsList.classList.toggle('has-tabs-after', overflow.after)
    }
    rsTabsList.addEventListener('scroll', updateTabOverflow, { passive: true })
    globalThis.ResizeObserver?.prototype && new ResizeObserver(updateTabOverflow).observe(rsTabsList)
    $('#reader-settings').addEventListener('toggle', updateTabOverflow)
    updateTabOverflow()
  }
  const seek = $('#seek')
  seek.addEventListener('change', () => {
    const target = Number(seek.value) / 1000
    const position = positions[Math.min(positions.length - 1, Math.max(0, Math.round(target * (positions.length - 1))))]
    timing?.begin('scrubber jump')
    if (position) navigator.go(position, false, () => {})
  })

  bookSearch = createReadiumContents({
    $, document, library, id, publication, order, base, timing, step, Locator, navigator,
  }).search

  for (const event of ['pointermove', 'pointerdown', 'keydown']) document.addEventListener(event, wake)
  document.addEventListener('keydown', handleKey)
  addEventListener('resize', () => navigator.resizeHandler?.())
  wake()
  window.__readium = { navigator, publication }
} catch (error) {
  console.error(error)
  fail(error?.message || 'Something went wrong.')
}
