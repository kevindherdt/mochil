import assert from 'node:assert/strict'
import { chromium } from 'playwright'

// Phone-sized regressions that unit tests cannot see: pages that jump, taps that land on the wrong control, panels off screen.
// Needs a running server with a music and a book library (BOBOBOOKS_BASE_URL, OPDSHELF_USERNAME/OPDSHELF_PASSWORD).
const base = process.env.BOBOBOOKS_BASE_URL || 'http://127.0.0.1:8099'
const credentials = process.env.OPDSHELF_USERNAME ? { username: process.env.OPDSHELF_USERNAME, password: process.env.OPDSHELF_PASSWORD || '' } : undefined
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || '/usr/bin/chromium', headless: true, args: ['--autoplay-policy=no-user-gesture-required'] })

async function phone(layout) {
  const context = await browser.newContext({ viewport: { width: 412, height: 900 }, isMobile: true, hasTouch: true, httpCredentials: credentials })
  const page = await context.newPage()
  const errors = []
  page.on('pageerror', error => errors.push(error.message))
  await page.addInitScript(value => { localStorage.setItem('bobobooks-music-layout', value); localStorage.setItem('bobobooks-theme-mode', 'dark') }, layout)
  return { page, errors, context }
}

async function openTracks(page) {
  await page.goto(`${base}/#/library/music`)
  await page.locator('.destination-rail button', { hasText: 'Tracks' }).first().click()
  await page.waitForSelector('#audio-items>.audio-item')
  // Scroll the way a person does, in steps, so rows pass through the screen and are measured; load a few more pages on the way.
  for (let y = 0; y < 9000; y += 450) { await page.evaluate(top => window.scrollTo(0, top), y); await page.waitForTimeout(60) }
  await page.waitForTimeout(1500)
  await page.waitForTimeout(800)
}

for (const layout of ['list', 'covers']) {
  const { page, errors, context } = await phone(layout)
  await openTracks(page)
  const rows = page.locator('#audio-items>.audio-item')
  assert.ok(await rows.count() > 100, `${layout}: need at least 100 tracks to test scrolling`)
  // The list may be rebuilt after a tap, so the same track is found again by its text.
  const mark = await page.evaluate(() => { const items = [...document.querySelectorAll('#audio-items>.audio-item')]; return items.find(item => item.getBoundingClientRect().top > 150).textContent })
  const anchor = () => page.evaluate(text => { const row = [...document.querySelectorAll('#audio-items>.audio-item')].find(item => item.textContent === text); return row ? [Math.round(row.getBoundingClientRect().top), Math.round(scrollY)] : ['row missing'] }, mark)
  for (const tap of [0, 1]) {
    const before = await anchor() // the second tap happens with the mini player already open
    const box = await page.evaluate(() => { const row = [...document.querySelectorAll('#audio-items .audio-item .audio-open')].find(item => { const r = item.getBoundingClientRect(); return r.top > 200 && r.bottom < 760 }); const r = row.getBoundingClientRect(); return { x: r.left + r.width / 2, y: r.top + r.height / 2 } })
    await page.touchscreen.tap(box.x, box.y)
    for (let i = 0; i < 6; i++) { await page.waitForTimeout(300); assert.deepEqual(await anchor(), before, `${layout}: the page moved after tap ${tap + 1} (was ${before}, now ${await anchor()})`) }
  }
  assert.deepEqual(errors, [], `${layout}: page errors`)
  await context.close()
}

{ // The options sheet must be fully on screen.
  const { page, context } = await phone('covers')
  await openTracks(page)
  await page.locator('.audio-view-menu > summary').first().click({ force: true })
  await page.waitForTimeout(500)
  const panel = await page.locator('.audio-view-menu[open] > div').boundingBox()
  assert.ok(panel.y >= 0 && panel.y + panel.height <= 900, `options sheet off screen: ${JSON.stringify(panel)}`)
  await context.close()
}

{ // Inside a series: the back arrow takes the tap, and there is no A-Z strip.
  const { page, context } = await phone('covers')
  await page.goto(`${base}/#/library/books`)
  await page.waitForSelector('.series-card .cover-frame')
  await page.locator('.series-card .cover-frame').nth(2).tap()
  await page.waitForSelector('.series-hub .back-button')
  const top = await page.evaluate(() => { const r = document.querySelector('.series-hub .back-button').getBoundingClientRect(); return document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2).closest('button')?.className })
  assert.equal(top, 'back-button', `the back arrow is covered by: ${top}`)
  assert.equal(await page.evaluate(() => getComputedStyle(document.querySelector('#alphabet')).display), 'none', 'A-Z strip should be hidden inside a series')
  await context.close()
}

{ // Phone bottom bar: shown, switches library, and the mini-player rests right above it.
  const { page, context } = await phone('covers')
  await openTracks(page)
  await page.locator('#audio-items .audio-open').nth(2).tap()
  await page.waitForTimeout(2000)
  const gap = await page.evaluate(() => { const nav = document.querySelector('.bottom-nav').getBoundingClientRect(), player = document.querySelector('.audio-player').getBoundingClientRect(); return { navVisible: nav.height > 40, gap: Math.round(nav.top - player.bottom) } })
  assert.ok(gap.navVisible, 'bottom bar missing on a phone')
  assert.ok(Math.abs(gap.gap) <= 1, `mini-player is not resting on the bottom bar: ${gap.gap}px apart`)
  await page.locator('.bottom-nav button', { hasText: 'Books' }).first().tap()
  await page.waitForFunction(() => document.querySelector('#filters').selectedOptions[0].textContent === 'Books')
  await context.close()
}

await browser.close()
console.log('browser stability smoke passed')
