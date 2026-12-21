import assert from 'node:assert/strict'
import { webcrypto } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { runInNewContext } from 'node:vm'

// The parity tests above can only regex-match the reader script. This one actually
// executes reader-readium.js against a stubbed browser and Readium navigator, so an
// undeclared identifier, bad import or broken wiring throws during init instead of
// surfacing as a silent redirect in a real browser.
const source = await readFile(new URL('../static/reader-readium.js', import.meta.url), 'utf8')

const fakeElement = (selector, calls) => ({
  selector,
  textContent: '',
  innerHTML: '',
  value: '',
  disabled: false,
  hidden: false,
  open: false,
  dataset: {},
  classList: { add() {}, remove() {}, toggle() {}, contains() { return false } },
  style: { setProperty() {} },
  setAttribute() {},
  getAttribute() { return null },
  addEventListener() {},
  removeEventListener() {},
  append() {},
  remove() {},
  querySelector() { return null },
  querySelectorAll() { return [] },
  showModal() { this.open = true },
  close() { this.open = false; calls.closes.push(selector) },
  focus() {},
  click() {},
})

function storage() {
  const map = new Map()
  return {
    getItem: key => (map.has(key) ? map.get(key) : null),
    setItem: (key, value) => { map.set(key, String(value)) },
    removeItem: key => { map.delete(key) },
  }
}

async function runReader({ locationSearch = '', manifestResponse = { ok: true, status: 200, json: async () => ({}) } } = {}) {
  const body = source.replace(/^import .*$/gm, '')
  assert.ok(!/^import\s/m.test(body), 'every import line is stubbed by this test')

  const calls = {
    redirects: [], fetches: [], intervals: [], timeouts: [], closes: [],
    fullscreen: [], historyBacks: 0, remoteChecks: 0, historyOpens: 0,
    syncChecks: [], syncConfig: null, offersConfig: null, historyConfig: null,
  }
  const elements = new Map()
  const element = selector => {
    if (!elements.has(selector)) elements.set(selector, fakeElement(selector, calls))
    return elements.get(selector)
  }
  const docListeners = {}
  const globalListeners = {}

  const document = {
    visibilityState: 'visible',
    title: '',
    fullscreenElement: null,
    activeElement: null,
    documentElement: {
      dataset: {},
      style: { setProperty() {} },
      requestFullscreen() { calls.fullscreen.push('enter'); return Promise.resolve() },
    },
    body: { classList: { add() {}, remove() {}, toggle() {} } },
    exitFullscreen() { calls.fullscreen.push('exit'); return Promise.resolve() },
    createElement(tag) { return fakeElement(`created:${tag}`, calls) },
    querySelector(selector) {
      // The tab overflow observer only runs when the dialog has a real tab list.
      if (selector === '#reader-settings .rs-tabs') return null
      return element(selector)
    },
    querySelectorAll() { return [] },
    addEventListener(type, fn) { (docListeners[type] ??= []).push(fn) },
    removeEventListener() {},
  }

  const location = {
    pathname: '/read/books/one',
    origin: 'https://mochil.example',
    search: locationSearch,
    href: 'https://mochil.example/read/books/one',
    replace(url) { calls.redirects.push(url) },
  }

  const sync = {
    latestAnchor: null,
    latestPosition: null,
    revision: 1,
    applyingRemote: false,
    scheduleCalls: [],
    acceptCalls: [],
    saved: [],
    start() { this.started = true },
    async load() { return null },
    async save(position, keepalive) { this.saved.push({ position, keepalive }) },
    schedule(position) { this.latestPosition = position; this.scheduleCalls.push(position) },
    cancelScheduled() { this.cancelled = true },
    acceptRemote(position, status) { this.acceptCalls.push({ position, status }) },
    claimLocal(position) { this.claimed = position },
  }
  calls.sync = sync

  const syncOffers = {
    checkForRemotePosition: async () => { calls.remoteChecks++; return false },
    offerKoSyncPosition: async () => {},
    goToServerPosition: async () => false,
  }

  const manifest = {
    metadata: { title: { getTranslation: () => 'Test Book' } },
    readingOrder: { items: [{ href: 'one.xhtml', type: 'application/xhtml+xml' }] },
    toc: { items: [] },
    resources: { items: [] },
    setSelfLink() {},
  }

  class EpubNavigator {
    constructor(host, publication, callbacks, positions, initial, options) {
      calls.navigator = { host, publication, callbacks, positions, initial, options }
      this.callbacks = callbacks
      calls.navInstance = this
    }
    async load() { return true }
    submitPreferences() { return Promise.resolve() }
    get currentLocator() {
      return { href: 'one.xhtml', locations: { totalProgression: 0.1 } }
    }
    go(...args) { calls.go = args }
    goForward() {}
    goBackward() {}
  }
  class HttpFetcher {}
  class Locator {
    static deserialize(value) { return value }
  }
  class Publication {
    constructor({ manifest: value }) { this.manifest = value }
    get readingOrder() { return this.manifest.readingOrder }
    async positionsFromManifest() {
      return [{ serialize() { return { href: 'one.xhtml', locations: { totalProgression: 0.1 } } } }]
    }
  }

  const context = {
    document,
    location,
    history: { length: 1, back() { calls.historyBacks++ } },
    window: { requestIdleCallback() { return 0 }, __readium: null },
    navigator: { platform: 'Linux' },
    localStorage: storage(),
    sessionStorage: storage(),
    crypto: globalThis.crypto ?? webcrypto,
    URL,
    URLSearchParams,
    DOMParser: class { parseFromString() { return {} } },
    matchMedia: () => ({ matches: false }),
    fetch: async (url, options = {}) => {
      calls.fetches.push({ url: String(url), method: options.method || 'GET' })
      if (String(url).endsWith('/manifest.json')) return manifestResponse
      return { ok: true, status: 200, json: async () => ({}), text: async () => '' }
    },
    setTimeout: (callback, ms) => { calls.timeouts.push({ callback, ms }); return calls.timeouts.length },
    clearTimeout() {},
    setInterval: (callback, ms) => { calls.intervals.push({ callback, ms }); return calls.intervals.length },
    clearInterval() {},
    addEventListener: (type, fn) => { (globalListeners[type] ??= []).push(fn) },
    console: {
      log() {},
      warn(...args) { calls.consoleWarn = args },
      error(...args) { calls.consoleError = args },
    },
    createReaderTiming: () => ({ begin() {}, land() {}, add() {} }),
    createReaderPositionSync: options => { calls.syncConfig = options; return sync },
    selectInitialReadingPosition: () => ({ source: 'local', position: null }),
    anchorFromFrame: () => null,
    findTextRatio: () => null,
    positionFromLocator: locator => locator?.locations
      ? { fraction: Number(locator.locations.totalProgression) || 0, cfi: '', locators: {} }
      : null,
    resolveKoReaderLocator: () => null,
    resolveRemotePosition: async () => null,
    createReadAlong: () => ({}),
    loadReadAlong: async () => null,
    mountReadiumNarration: async () => null,
    createReaderSearch: () => ({ attachDocument() {} }),
    createReaderHardcover: () => ({ refresh() {} }),
    createReadiumSearch: () => ({}),
    highlightNear: () => null,
    clearHighlight() {},
    tapAction: () => 'menu',
    savedTapZones: () => 'edges',
    applyMotion() {},
    loadReaderSettings: () => ({
      fontSize: 1, fontFamily: '', flow: 'paginated', lineHeight: 1.6,
      pageGutter: 24, columnCount: 1, theme: 'light',
    }),
    saveReaderSettings() {},
    readiumPreferences: () => ({}),
    createCustomFontManager: () => ({ list: () => [], close() {} }),
    observeFontFrames: () => () => {},
    restoreFontSelection: async () => {},
    removeSelectedFont: async () => {},
    createFontSelectionActions: () => ({ select() {}, upload: async () => {}, invalidate() {} }),
    createReadiumContents: () => ({ search: null }),
    createReaderPositionHistory: options => {
      calls.historyConfig = options
      return { open: async () => { calls.historyOpens++ } }
    },
    createReadiumSyncOffers: options => { calls.offersConfig = options; return syncOffers },
    runReaderSyncCheck: options => { calls.syncChecks.push(options) },
    EpubNavigator,
    Manifest: { deserialize: () => manifest },
    Publication,
    HttpFetcher,
    Locator,
    railOverflow: () => ({ before: false, after: false }),
  }

  const code = `'use strict';\n(async () => {\n${body}\n})()`
  await runInNewContext(code, context, { filename: 'reader-readium.js' })
  // Let the non-blocking read-along/narration probe settle before checking for errors.
  await new Promise(resolve => setImmediate(resolve))

  return { calls, element, docListeners, globalListeners, sync, syncOffers, context }
}

test('the Readium reader module initializes and wires the declared sync binding', async () => {
  const harness = await runReader()
  const { calls, sync } = harness

  assert.deepEqual(calls.redirects, [], 'the reader must not redirect anywhere')
  assert.equal(calls.consoleError, undefined, 'module init threw no error')
  assert.ok(calls.syncConfig, 'position sync was created')
  assert.equal(calls.syncConfig.endpoint, '/api/reading/books/one')
  assert.equal(sync.started, true)

  assert.ok(calls.navigator, 'the Readium navigator was created')
  assert.equal(calls.offersConfig.library, 'books')
  assert.equal(calls.offersConfig.id, 'one')
  assert.equal(calls.offersConfig.readingSync, sync, 'sync offers receive the declared sync instance')
  assert.equal(calls.historyConfig.readingSync, sync, 'position history receives the declared sync instance')
  assert.equal(calls.historyConfig.endpoint, '/api/reading/books/one')
  assert.equal(calls.historyConfig.goToPosition, harness.syncOffers.goToServerPosition)

  calls.historyConfig.closeSettings()
  assert.ok(calls.closes.includes('#reader-settings'), 'history closes the Readium settings dialog')
})

test('the Readium reader polls sync every 30 seconds and checks when the tab becomes visible', async () => {
  const harness = await runReader()
  const { calls, docListeners } = harness

  assert.equal(calls.intervals.length, 1)
  assert.equal(calls.intervals[0].ms, 30000)
  await calls.intervals[0].callback()
  assert.equal(calls.remoteChecks, 1)

  const visibilityHandlers = docListeners.visibilitychange ?? []
  assert.ok(visibilityHandlers.length >= 1)
  harness.context.document.visibilityState = 'visible'
  for (const handler of visibilityHandlers) handler()
  assert.equal(calls.remoteChecks, 2, 'visibilitychange triggers a check while visible')
})

test('a navigator position change schedules the local position and accepts remote moves', async () => {
  const harness = await runReader()
  const { calls, sync } = harness
  const locator = { href: 'one.xhtml', locations: { totalProgression: 0.2, progression: 0.1 } }

  calls.navigator.callbacks.positionChanged(locator)
  assert.equal(sync.scheduleCalls.length, 2, 'local navigation schedules a sync save')
  assert.equal(sync.scheduleCalls.at(-1).fraction, 0.2)

  sync.applyingRemote = true
  calls.navigator.callbacks.positionChanged({ href: 'one.xhtml', locations: { totalProgression: 0.4, progression: 0.2 } })
  assert.equal(sync.acceptCalls.length, 1, 'a programmatic move is accepted instead of rescheduled')
  assert.equal(sync.acceptCalls[0].position.fraction, 0.4)
})

test('finish, full screen, check-for-updates and recent-positions controls are wired end to end', async () => {
  const harness = await runReader()
  const { calls, element } = harness

  await element('#mark-finished').onclick()
  assert.deepEqual(calls.fetches.at(-1), { url: '/api/reading/books/one/finish', method: 'POST' })
  assert.equal(harness.context.location.href, '/', 'finishing leaves the reader like Back does')

  element('#fullscreen').onclick()
  harness.context.document.fullscreenElement = harness.context.document.documentElement
  element('#fullscreen').onclick()
  assert.deepEqual(calls.fullscreen, ['enter', 'exit'])

  calls.closes.length = 0
  element('#sync-now').onclick()
  assert.ok(calls.closes.includes('#reader-settings'), 'checking for updates closes settings first')
  assert.equal(calls.syncChecks.length, 1)
  assert.equal(calls.syncChecks[0].button, element('#sync-now'))
  assert.equal(calls.syncChecks[0].status, element('#sync-status'))
  assert.equal(calls.syncChecks[0].checkForRemotePosition, harness.syncOffers.checkForRemotePosition)

  element('#reading-history').onclick()
  assert.ok(calls.closes.includes('#reader-settings'), 'recent positions closes settings first')
  assert.equal(calls.historyOpens, 1)

  element('#close-history').onclick()
  element('#restore-cancel').onclick()
  assert.ok(element('#position-history').open === false)
  assert.ok(element('#restore-position').open === false)
})

test('unsupported books fail with a plain message and no redirect', async () => {
  const harness = await runReader({
    locationSearch: '?engine=classic',
    manifestResponse: { ok: false, status: 404, json: async () => ({}) },
  })
  const { calls, element } = harness
  assert.deepEqual(calls.redirects, [], 'an unsupported format must not redirect to a retired reader')
  assert.match(element('#loading strong').textContent, /cannot be opened in the browser reader/i)
  assert.match(element('#loading-detail').textContent, /download/i)
})

test('the Readium reader page references freshly versioned scripts and styles', async () => {
  const html = await readFile(new URL('../static/reader-readium.html', import.meta.url), 'utf8')
  assert.match(html, /<script type="module" src="\/assets\/reader-readium\.js\?v=\d+"><\/script>/)
  assert.match(html, /<link rel="stylesheet" href="\/assets\/reader-readium\.css\?v=\d+">/)
  assert.doesNotMatch(html, /reader-readium-engine|reader-engine-redirect|engine=classic/)
})
