import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { chromium } from 'playwright'

// Exercise the actual settings markup, controller and Readium storage in a browser.
test('reading defaults use the reader storage and preserve other choices', async t => {
  const server = createServer(async (req, res) => {
    try {
      const name = new URL(req.url, 'http://localhost').pathname.slice(1) || 'index.html'
      if (!/^[\w.-]+$/.test(name)) throw Error('invalid path')
      let body = await readFile(new URL(`../static/${name}`, import.meta.url), 'utf8')
      if (name === 'index.html') body = body.replace(/<script type="module" src="\/assets\/app\.js[^>]*><\/script>/, '')
      res.setHeader('Content-Type', name.endsWith('.js') ? 'text/javascript' : 'text/html')
      res.end(body)
    } catch { res.statusCode = 404; res.end() }
  }).listen(0, '127.0.0.1')
  await new Promise(resolve => server.once('listening', resolve))
  t.after(() => server.close())
  let browser
  try { browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || '/usr/bin/chromium', headless: true, args: ['--no-sandbox'] }) }
  catch (error) { t.skip(`Chromium unavailable: ${error.message}`); return }
  t.after(() => browser.close())
  const page = await browser.newPage()
  await page.goto(`http://127.0.0.1:${server.address().port}/`)
  assert.equal(await page.locator('[data-settings-tab="reading"]').count(), 1, 'Reading tab is available in Settings')
  await page.evaluate(async () => {
    const { saveReaderSettings } = await import('/reader-settings.js')
    saveReaderSettings(localStorage, { fontSize: 1.3, fontFamily: 'serif', lineHeight: 1.8, flow: 'scrolled', columnCount: 2, pageGutter: 24, theme: 'sepia' })
    localStorage.setItem('bobobooks-position:books:1', 'position')
    const { createReadingDefaults } = await import('/reading-defaults-settings.js')
    window.readingDefaults = createReadingDefaults({ document, storage: localStorage })
    window.readingDefaults.bind()
    window.readingDefaults.load()
  })
  await page.locator('#settings-view').evaluate(el => { el.hidden = false })
  await page.locator('[data-settings-panel="reading"]').evaluate(el => { el.hidden = false })
  assert.equal(await page.locator('#reading-default-font').inputValue(), 'serif')
  assert.equal(await page.locator('#reading-default-size').inputValue(), '130')
  assert.match(await page.locator('[data-settings-panel="reading"]').innerText(), /this browser/i)
  await page.locator('#reading-default-font').selectOption('monospace')
  const stored = await page.evaluate(async () => ({ settings: (await import('/reader-settings.js')).loadReaderSettings(localStorage), position: localStorage.getItem('bobobooks-position:books:1') }))
  assert.deepEqual(stored.settings, { fontSize: 1.3, fontFamily: 'monospace', lineHeight: 1.8, flow: 'scrolled', columnCount: 2, pageGutter: 24, theme: 'sepia' })
  assert.equal(stored.position, 'position')
  await page.locator('#reading-default-size').fill('')
  await page.locator('#reading-default-size').dispatchEvent('change')
  assert.equal(await page.locator('#reading-default-size').inputValue(), '130', 'empty size is rejected')
  assert.equal(await page.evaluate(async () => (await import('/reader-settings.js')).loadReaderSettings(localStorage).fontSize), 1.3)
})
