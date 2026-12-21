import assert from 'node:assert/strict'
import test from 'node:test'
import { createReadiumSyncOffers, runReaderSyncCheck } from '../static/reader-readium-sync-offers.js'
import { resolveKoReaderLocator } from '../static/readium-sync.js'

const response = (status, body) => ({ status, ok: status >= 200 && status < 300, json: async () => body })

function fakeElement(extra = {}) {
  return {
    open: false, textContent: '', disabled: false, className: '', children: [], attrs: {},
    setAttribute(name, value) { this.attrs[name] = value },
    getAttribute(name) { return this.attrs[name] },
    showModal() { this.open = true },
    close() { this.open = false },
    append(...parts) { this.children.push(...parts) },
    remove() { this.removed = true },
    querySelector: () => null,
    ...extra,
  }
}

function setup({
  fetchImpl,
  serverPosition = { updated_at: 0, kosync_seen_at: 0, revision: 1 },
  initialPosition = { fraction: 0.1, cfi: '', locators: { readium: '{"href":"one.xhtml","locations":{"totalProgression":0.1}}' } },
  resolvePosition,
  resolveServerAnchor = async () => null,
  resolveKoReaderPosition = async () => ({
    locator: { href: 'two.xhtml', type: 'application/xhtml+xml', locations: { progression: 0, totalProgression: 0.5 } },
    accuracy: 'chapter',
  }),
  goToLocator,
} = {}) {
  const elements = new Map()
  const element = selector => {
    if (!elements.has(selector)) elements.set(selector, fakeElement())
    return elements.get(selector)
  }
  const body = fakeElement()
  const documentRef = {
    visibilityState: 'visible',
    querySelector: () => null,
    createElement(tag) { return fakeElement({ tag }) },
    body,
  }
  let current = initialPosition
  const navigated = []
  const go = goToLocator || (async locator => {
    navigated.push(locator)
    const total = Number(locator?.locations?.totalProgression)
    current = { fraction: Number.isFinite(total) ? total : 0.6, cfi: '', locators: { readium: JSON.stringify(locator) } }
  })
  const accepted = []
  const claimed = []
  const saved = []
  const anchor = { version: 1, spine_index: 0, exact: 'a long enough matching quote', prefix: '', suffix: '', progress: 0 }
  const readingSync = {
    revision: 2,
    applyingRemote: false,
    latestAnchor: anchor,
    acceptRemote(position, status) { accepted.push({ position: { ...position }, status }) },
    claimLocal(position) { claimed.push({ ...position }); return true },
    save(position, keepalive) { saved.push({ position: { ...position }, keepalive }); return Promise.resolve() },
    load: async () => serverPosition,
    get latestPosition() { return current },
  }
  const offers = createReadiumSyncOffers({
    $: element,
    library: 'books',
    id: 'one',
    deviceID: 'device-one',
    readingSync,
    currentReaderPosition: () => current,
    resolvePosition: resolvePosition || (async position => ({
      locator: { href: 'one.xhtml', type: 'application/xhtml+xml', locations: { progression: 0, totalProgression: Number(position?.fraction) || 0 } },
      accuracy: 'exact',
    })),
    resolveServerAnchor,
    resolveKoReaderPosition,
    goToLocator: go,
    goToFraction: async fraction => {
      navigated.push({ fraction })
      current = { fraction, cfi: '', locators: {} }
    },
    fetchImpl,
    documentRef,
    setTimeoutImpl: () => ({ unref() {} }),
  })
  return { offers, element, body, documentRef, navigated, readingSync, accepted, claimed, saved, setCurrent: value => { current = value }, getCurrent: () => current }
}

test('opening a book follows a newer KOReader place without asking and records it', async () => {
  const requests = []
  const fetchImpl = async (url, options = {}) => {
    requests.push({ url, method: options.method || 'GET', body: options.body ? JSON.parse(options.body) : null })
    if (url.endsWith('/sync')) {
      return response(200, {
        ready: true,
        remote: { device: 'Libra', device_id: 'device-two', percentage: 0.75, timestamp: 2000, document: 'doc', progress: '/body/DocFragment[2]/body/p/text().0' },
      })
    }
    if (url.endsWith('/kosync-seen')) return response(200, { revision: 7 })
    return response(404, null)
  }
  const serverPosition = { updated_at: 1000, kosync_seen_at: 0, revision: 2 }
  const resolved = { locator: { href: 'two.xhtml', type: 'application/xhtml+xml', locations: { progression: 0, totalProgression: 0.6 } }, accuracy: 'chapter' }
  const ctx = setup({ fetchImpl, serverPosition, resolveKoReaderPosition: async () => resolved })

  await ctx.offers.offerKoSyncPosition(serverPosition, { auto: true })

  assert.deepEqual(requests[0], { url: '/api/books/books/one/sync', method: 'GET', body: null })
  assert.equal(ctx.element('#sync-position').open, false)
  assert.equal(ctx.navigated.length, 1)
  assert.deepEqual(ctx.navigated[0], resolved.locator)
  assert.equal(ctx.readingSync.applyingRemote, false)
  assert.deepEqual(requests[1], {
    url: '/api/reading/books/one/kosync-seen', method: 'POST',
    body: { timestamp: 2000, cfi: '', fraction: 0.6, web_anchor: ctx.readingSync.latestAnchor },
  })
  assert.equal(ctx.readingSync.revision, 7)
  assert.equal(ctx.accepted.length, 1)
  assert.equal(ctx.accepted[0].status, 'Synced from KOReader')
  assert.equal(ctx.accepted[0].position.fraction, 0.6)
  const toast = ctx.body.children[0]
  assert.equal(toast.className, 'sync-toast')
  assert.equal(toast.attrs.role, 'status')
  assert.equal(toast.children[0].textContent, 'Continued from Libra')
  assert.equal(toast.children[1].textContent, 'Stay here')
})

test('a KOReader candidate for a renamed file asks first, links, then accepts the place', async () => {
  const requests = []
  const fetchImpl = async (url, options = {}) => {
    requests.push({ url, method: options.method || 'GET', body: options.body ? JSON.parse(options.body) : null })
    if (url.endsWith('/sync')) {
      return response(200, {
        ready: true, document: 'doc',
        candidate: { device: 'Kindle', device_id: 'device-two', percentage: 0.4, timestamp: 1500, document: 'doc123', progress: '/body/DocFragment[2]/body/p/text().0' },
      })
    }
    if (url.endsWith('/kosync-link')) return response(200, { revision: 8 })
    if (url.endsWith('/kosync-seen')) return response(200, { revision: 9 })
    return response(404, null)
  }
  const resolved = { locator: { href: 'two.xhtml', type: 'application/xhtml+xml', locations: { progression: 0.2, totalProgression: 0.6 } }, accuracy: 'text' }
  const ctx = setup({ fetchImpl, serverPosition: { updated_at: 0, kosync_seen_at: 0, revision: 1 }, resolveKoReaderPosition: async () => resolved })

  await ctx.offers.offerKoSyncPosition({ updated_at: 0, kosync_seen_at: 0, revision: 1 })

  const dialog = ctx.element('#sync-position')
  assert.equal(dialog.open, true)
  assert.match(ctx.element('#sync-detail').textContent, /Kindle recently pushed the matching text in the book for a renamed or different file\. Is this the same book\?/)
  assert.equal(ctx.element('#sync-open').textContent, 'Link and go there')

  await ctx.element('#sync-open').onclick()

  assert.equal(dialog.open, false)
  assert.equal(requests.length, 3)
  assert.deepEqual(requests[1], { url: '/api/reading/books/one/kosync-link', method: 'POST', body: { document: 'doc123' } })
  assert.deepEqual(requests[2], {
    url: '/api/reading/books/one/kosync-seen', method: 'POST',
    body: { timestamp: 1500, cfi: '', fraction: 0.6, web_anchor: ctx.readingSync.latestAnchor },
  })
  assert.deepEqual(ctx.navigated[0], resolved.locator)
  assert.equal(ctx.readingSync.revision, 9)
  assert.equal(ctx.accepted[0].status, 'Synced from KOReader')
})

test('staying here marks the KOReader offer seen and claims the local position', async () => {
  const requests = []
  const fetchImpl = async (url, options = {}) => {
    requests.push({ url, method: options.method || 'GET', body: options.body ? JSON.parse(options.body) : null })
    if (url.endsWith('/sync')) {
      return response(200, { ready: true, remote: { device: 'Kindle', device_id: 'device-two', percentage: 0.4, timestamp: 1200, document: 'doc' } })
    }
    if (url.endsWith('/kosync-seen')) return response(200, { revision: 12 })
    return response(404, null)
  }
  const localPosition = { fraction: 0.25, cfi: '', locators: { readium: '{"href":"one.xhtml","locations":{"totalProgression":0.25}}' } }
  const ctx = setup({ fetchImpl, initialPosition: localPosition })
  const serverPosition = { updated_at: 0, kosync_seen_at: 0, revision: 1 }

  await ctx.offers.offerKoSyncPosition(serverPosition)
  assert.equal(ctx.element('#sync-position').open, true)
  assert.equal(ctx.element('#sync-detail').textContent, 'Kindle has the start of the matching EPUB section.')

  await ctx.element('#sync-stay').onclick()

  assert.equal(ctx.element('#sync-position').open, false)
  assert.deepEqual(requests.at(-1), { url: '/api/reading/books/one/kosync-seen', method: 'POST', body: { timestamp: 1200 } })
  assert.equal(ctx.readingSync.revision, 12)
  assert.deepEqual(ctx.claimed, [localPosition])
  assert.deepEqual(ctx.saved.map(entry => entry.position), [localPosition])
})

test('a newer server position is offered, and following it accepts the remote place', async () => {
  const serverPosition = { revision: 5, fraction: 0.8, device_id: 'device-two', device_name: 'Tablet', updated_at: 5000 }
  const ctx = setup({
    fetchImpl: async () => { throw new Error('server offers do not need KoSync') },
    serverPosition,
    resolvePosition: async position => ({
      locator: { href: 'two.xhtml', type: 'application/xhtml+xml', locations: { progression: 0.3, totalProgression: Number(position.fraction) } },
      accuracy: 'exact',
    }),
  })

  const offered = await ctx.offers.checkForRemotePosition()

  assert.equal(offered, true)
  assert.equal(ctx.element('#sync-position').open, true)
  assert.equal(ctx.element('#sync-detail').textContent, 'Tablet is at 80%.')
  assert.equal(ctx.element('#sync-open').textContent, 'Go there')

  await ctx.element('#sync-open').onclick()

  assert.equal(ctx.element('#sync-position').open, false)
  assert.equal(ctx.navigated[0].href, 'two.xhtml')
  assert.equal(ctx.readingSync.applyingRemote, false)
  assert.equal(ctx.accepted[0].status, 'Synced from another device')
  assert.equal(ctx.accepted[0].position.fraction, 0.8)
})

test('a server revision on the same page is acknowledged without a dialog', async () => {
  const serverPosition = { revision: 5, fraction: 0.1, device_id: 'device-one', updated_at: 5000 }
  const requests = []
  const ctx = setup({
    fetchImpl: async url => {
      requests.push(url)
      return response(200, { ready: true })
    },
    serverPosition,
    initialPosition: { fraction: 0.1, cfi: '', locators: {} },
  })

  const offered = await ctx.offers.checkForRemotePosition()

  assert.equal(offered, false)
  assert.equal(ctx.element('#sync-position').open, false)
  assert.deepEqual(requests, ['/api/books/books/one/sync'])
  assert.equal(ctx.accepted[0].status, 'Synced')
  assert.equal(ctx.accepted[0].position.fraction, 0.1)
})

test('a check waits while hidden, while applying a remote move, or while a dialog is open', async () => {
  let loads = 0
  const ctx = setup({
    fetchImpl: async () => { throw new Error('nothing should be fetched') },
    serverPosition: { revision: 1, fraction: 0.1 },
  })
  ctx.readingSync.load = async () => { loads++; return { revision: 1, fraction: 0.1 } }
  ctx.documentRef.visibilityState = 'hidden'
  assert.equal(await ctx.offers.checkForRemotePosition(), false)
  ctx.documentRef.visibilityState = 'visible'
  ctx.readingSync.applyingRemote = true
  assert.equal(await ctx.offers.checkForRemotePosition(), false)
  ctx.readingSync.applyingRemote = false
  ctx.element('#sync-position').open = true
  assert.equal(await ctx.offers.checkForRemotePosition(), false)
  assert.equal(loads, 0)
})

test('Check for updates reports up to date or could not check and re-enables the button', async () => {
  const timers = []
  const button = fakeElement({ textContent: 'Check for updates' })
  const status = fakeElement()
  await runReaderSyncCheck({
    button, status, checkForRemotePosition: async () => false,
    setTimeoutImpl: callback => { timers.push(callback); return { unref() {} } },
  })
  assert.equal(button.textContent, 'Already up to date')
  assert.equal(status.textContent, 'Already up to date')
  assert.equal(button.disabled, true)
  timers.at(-1)()
  assert.equal(button.textContent, 'Check for updates')
  assert.equal(button.disabled, false)

  await runReaderSyncCheck({
    button, status, checkForRemotePosition: async () => { throw new Error('offline') },
    setTimeoutImpl: callback => { timers.push(callback); return { unref() {} } },
  })
  assert.equal(button.textContent, 'Could not check')
  assert.equal(status.textContent, 'Could not check')
  timers.at(-1)()
  assert.equal(button.textContent, 'Check for updates')
  assert.equal(button.disabled, false)
})

test('a KOReader XPointer resolves to the matching Readium reading-order chapter', () => {
  const readingOrder = [
    { href: 'one.xhtml', type: 'application/xhtml+xml' },
    { href: 'two.xhtml', type: 'application/xhtml+xml' },
  ]
  const positions = [
    { href: 'one.xhtml', locations: { totalProgression: 0 } },
    { href: 'one.xhtml', locations: { totalProgression: 0.25 } },
    { href: 'two.xhtml', locations: { totalProgression: 0.5 } },
  ]
  assert.deepEqual(resolveKoReaderLocator({ progress: '/body/DocFragment[2]/body/p/text().3' }, readingOrder, positions), {
    locator: { href: 'two.xhtml', type: 'application/xhtml+xml', locations: { progression: 0, totalProgression: 0.5 } },
    accuracy: 'chapter',
  })
  assert.equal(resolveKoReaderLocator({ progress: 'not an xpointer' }, readingOrder, positions), null)
  assert.equal(resolveKoReaderLocator({ progress: '/body/DocFragment[9]/body' }, readingOrder, positions), null)
})
