import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import { createReaderPositionHistory } from '../static/reader-position-history.js'

const htmlPath = new URL('../static/reader-readium.html', import.meta.url)
const jsPath = new URL('../static/reader-readium.js', import.meta.url)

test('the Readium reader page carries finish, full screen, sync recovery and history controls', async () => {
  const html = await readFile(htmlPath, 'utf8')
  for (const id of ['mark-finished', 'fullscreen', 'sync-now', 'reading-history', 'sync-position', 'position-history', 'restore-position', 'sync-detail', 'sync-stay', 'sync-open', 'restore-detail', 'restore-confirm', 'restore-cancel', 'history-list', 'close-history', 'sync-status']) {
    assert.ok(html.includes(`id="${id}"`), `${id} is present`)
  }
  assert.match(html, /<button[^>]*id="sync-now"[^>]*>Check for updates<\/button>/)
  assert.match(html, /<button[^>]*id="reading-history"[^>]*>Recent positions<\/button>/)
  assert.match(html, /<button[^>]*id="mark-finished"[^>]*>Mark as finished<\/button>/)
  assert.match(html, /<dialog id="sync-position"[^>]*aria-labelledby="sync-position-title"/)
  assert.match(html, /<h2 id="sync-position-title">Newer reading place<\/h2>/)
  assert.match(html, /<dialog id="position-history"[^>]*aria-labelledby="position-history-title"/)
  assert.match(html, /<dialog id="restore-position"[^>]*aria-labelledby="restore-position-title"/)
})

test('the Readium reader script wires the new controls to their shared helpers and endpoints', async () => {
  const source = await readFile(jsPath, 'utf8')
  assert.match(source, /import \{ createReaderPositionHistory \} from '\/assets\/reader-position-history\.js/)
  assert.match(source, /import \{ createReadiumSyncOffers, runReaderSyncCheck \} from '\/assets\/reader-readium-sync-offers\.js/)
  assert.match(source, /\$\('#mark-finished'\)\.onclick = async \(\) => \{[\s\S]*?\/api\/reading\/\$\{encodeURIComponent\(library\)\}\/\$\{encodeURIComponent\(id\)\}\/finish[\s\S]*?if \(response\.ok\) await leave\(\)/)
  assert.match(source, /\$\('#fullscreen'\)\.onclick = \(\) => document\.fullscreenElement \? document\.exitFullscreen\(\) : document\.documentElement\.requestFullscreen\(\)/)
  assert.match(source, /offerKoSyncPosition\(serverPosition, \{ auto: true \}\)/)
  assert.match(source, /setInterval\(\(\) => syncOffers\.checkForRemotePosition\(\)\.catch\(\(\) => \{\}\), 30000\)/)
  assert.match(source, /document\.addEventListener\('visibilitychange', \(\) => \{\s*if \(document\.visibilityState === 'visible'\) syncOffers\.checkForRemotePosition\(\)/)
  assert.match(source, /const sync = createReaderPositionSync\(\{/)
  assert.doesNotMatch(source, /\breadingSync\s*[.,)}]/, 'the script uses its declared sync binding, not an undeclared readingSync')
  assert.match(source, /readingSync: sync, currentReaderPosition/)
  assert.match(source, /deviceID, readingSync: sync, goToPosition: syncOffers\.goToServerPosition/)
  assert.match(source, /\$\('#sync-now'\)\.onclick = \(\) => \{\s*\$\('#reader-settings'\)\.close\(\)\s*runReaderSyncCheck\(\{/)
  assert.match(source, /button: \$\('#sync-now'\), status: \$\('#sync-status'\), checkForRemotePosition: syncOffers\.checkForRemotePosition/)
  assert.match(source, /\$\('#reading-history'\)\.onclick = \(\) => \{\s*\$\('#reader-settings'\)\.close\(\)\s*positionHistory\.open\(\)/)
  assert.match(source, /closeSettings: \(\) => \$\('#reader-settings'\)\.close\(\)/)
})

test('the mark-finished control POSTs the finish endpoint and then leaves the reader', async () => {
  const source = await readFile(jsPath, 'utf8')
  const handler = source.match(/\$\('#mark-finished'\)\.onclick = (async \(\) => \{[\s\S]*?\n  \})/)
  assert.ok(handler, 'the mark-finished handler exists')
  const requests = []
  let leaves = 0
  let ok = true
  const fetch = async (url, options) => {
    requests.push({ url, method: options?.method })
    return { ok }
  }
  const leave = async () => { leaves++ }
  const run = runInNewContext(`(${handler[1]})`, { $: () => ({}), fetch, leave, library: 'shelf', id: 'b 1', encodeURIComponent })

  await run()
  assert.deepEqual(requests, [{ url: '/api/reading/shelf/b%201/finish', method: 'POST' }])
  assert.equal(leaves, 1)

  ok = false
  await run()
  assert.equal(leaves, 1, 'a failed finish request does not leave the reader')
})

test('the full screen control toggles requestFullscreen and exitFullscreen', async () => {
  const source = await readFile(jsPath, 'utf8')
  const handler = source.match(/\$\('#fullscreen'\)\.onclick = (\(\) => document\.fullscreenElement \? document\.exitFullscreen\(\) : document\.documentElement\.requestFullscreen\(\))/)
  assert.ok(handler, 'the fullscreen handler exists')
  const calls = []
  const document = {
    fullscreenElement: null,
    documentElement: { requestFullscreen() { calls.push('enter') } },
    exitFullscreen() { calls.push('exit') },
  }
  const toggle = runInNewContext(`(${handler[1]})`, { document, $: () => ({}) })
  toggle()
  document.fullscreenElement = document.documentElement
  toggle()
  assert.deepEqual(calls, ['enter', 'exit'])
})

test('position history restores in the Readium reader and closes its own settings dialog', async () => {
  const elements = new Map()
  const element = selector => {
    if (!elements.has(selector)) {
      elements.set(selector, {
        open: false, innerHTML: '', textContent: '', children: [],
        showModal() { this.open = true },
        close() { this.open = false },
        append(...parts) { this.children.push(...parts) },
      })
    }
    return elements.get(selector)
  }
  const buttons = []
  const entries = []
  const documentRef = {
    createElement(tag) {
      if (tag === 'span') {
        return {
          _text: '',
          set textContent(value) { this._text = String(value) },
          get textContent() { return this._text },
          get innerHTML() { return this._text.replaceAll('&', '&amp;').replaceAll('<', '&lt;') },
        }
      }
      const button = { onclick: null }
      buttons.push(button)
      const entry = {
        className: '', innerHTML: '', children: [],
        append(...parts) { this.children.push(...parts) },
        querySelector(selector) { return selector === 'button' ? button : null },
      }
      entries.push(entry)
      return entry
    },
  }
  const requests = []
  const restored = { fraction: 0.62, cfi: '', locators: { readium: '{"href":"two.xhtml"}' }, revision: 5, device_id: 'device-one', updated_at: 1700000100 }
  const fetchImpl = async (url, options = {}) => {
    requests.push({ url, method: options.method || 'GET', body: options.body ? JSON.parse(options.body) : null })
    if (options.method === 'POST') return { ok: true, status: 200, json: async () => restored }
    return {
      ok: true, status: 200,
      json: async () => [{ fraction: 0.62, device_id: 'device-two', updated_at: 1700000000, revision: 3 }],
    }
  }
  let current = { fraction: 0.1, cfi: '', locators: {} }
  const accepted = []
  const locations = []
  const readingSync = {
    revision: 4, applyingRemote: false,
    acceptRemote(position, status) { accepted.push({ position: { ...position }, status }) },
  }
  let settingsClosed = 0
  const history = createReaderPositionHistory({
    $: selector => selector === '#reading-options' ? null : element(selector),
    endpoint: '/api/reading/books/one',
    deviceID: 'device-one', readingSync,
    goToPosition: async position => { locations.push(position); current = { ...position } },
    currentPosition: () => current,
    renderLocation: value => { locations.push(['render', value]) },
    closeSettings: () => { settingsClosed++ },
    fetchImpl, documentRef,
  })

  await history.open()
  assert.equal(element('#position-history').open, true)
  assert.equal(entries.length, 1)
  assert.match(entries[0].innerHTML, /62% · device-two/)
  assert.match(entries[0].innerHTML, />Restore<\/button>/)

  await buttons[0].onclick()
  assert.equal(element('#restore-position').open, true)
  assert.match(element('#restore-detail').textContent, /^Return to 62% from device-two, saved .+\?$/)

  await element('#restore-confirm').onclick()

  assert.deepEqual(requests.map(request => [request.url, request.method]), [
    ['/api/reading/books/one/history', 'GET'],
    ['/api/reading/books/one/history', 'POST'],
  ])
  assert.deepEqual(requests[1].body, { updated_at: 1700000000 })
  assert.equal(readingSync.revision, 5)
  assert.deepEqual(locations[0], restored)
  assert.deepEqual(locations[1], ['render', 'Restored'])
  assert.deepEqual(accepted, [{ position: restored, status: undefined }])
  assert.equal(settingsClosed, 1)
  assert.equal(element('#restore-position').open, false)
  assert.equal(element('#position-history').open, false)
  assert.equal(readingSync.applyingRemote, false)
})
