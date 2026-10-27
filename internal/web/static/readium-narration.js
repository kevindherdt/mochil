// Narration for the Readium reader: finds out whether the server can speak,
// adds the play button, and connects the narration player to the chapter that
// is on screen (which sentence is showing, marking it, turning pages, moving
// on to the next chapter).
import { chapterSentences } from './narration-text.js?v=1'
import { createNarrationPlayer, narrationRates } from './narration-player.js?v=1'

const MARK = 'bobo-narration'

export async function mountReadiumNarration({ $, navigator, order, step, Locator, title, storage = localStorage }) {
  let status
  try {
    const response = await fetch('/api/narration/status', { credentials: 'same-origin' })
    if (!response.ok) return null // the module is off
    status = await response.json()
  } catch { return null }
  if (!status?.available) return null

  const button = $('#narrate'), options = $('#narrate-options'), dialog = $('#narration-dialog')
  const frame = () => navigator._cframes?.[0]?.window
  const paint = () => { button.dataset.state = player.state; button.setAttribute('aria-pressed', String(player.state === 'playing')) }
  const notify = message => {
    const line = $('#location'), before = line.textContent
    line.textContent = message
    setTimeout(() => { if (line.textContent === message) line.textContent = before }, 6000)
  }

  const rangeOf = sentence => {
    const doc = frame()?.document
    if (!doc || sentence.startNode.ownerDocument !== doc) return null
    const range = doc.createRange()
    range.setStart(sentence.startNode, sentence.startOffset)
    range.setEnd(sentence.endNode, sentence.endOffset)
    return range
  }
  const inView = range => {
    const win = frame()
    const box = range.getClientRects()[0] || range.getBoundingClientRect()
    return { box, visible: box.left >= -1 && box.left < (win?.innerWidth || 0) - 8, after: box.left >= (win?.innerWidth || 0) - 8 }
  }

  const audio = new Audio()
  audio.preload = 'auto'
  const player = createNarrationPlayer({
    audio, storage, mediaSession: globalThis.navigator?.mediaSession,
    loadSentences: async () => chapterSentences(frame()?.document),
    firstOnPage: sentences => {
      const start = sentences.findIndex(sentence => { const range = rangeOf(sentence); return range && inView(range).visible })
      return start < 0 ? 0 : start
    },
    fetchAudio: async (text, voice, signal) => {
      const response = await fetch('/api/narration/speak', {
        method: 'POST', credentials: 'same-origin', signal,
        headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ text, voice }),
      })
      if (!response.ok) throw new Error((await response.text().catch(() => '')).trim() || `Narration returned ${response.status}.`)
      return URL.createObjectURL(await response.blob())
    },
    mark: sentence => {
      const win = frame(), range = rangeOf(sentence)
      if (!win?.CSS?.highlights || !range) return
      const doc = win.document
      if (!doc.getElementById('bobo-narration-style')) {
        const style = doc.createElement('style')
        style.id = 'bobo-narration-style'
        style.textContent = `::highlight(${MARK}){background-color:rgba(240,154,114,.45)}`
        doc.head.append(style)
      }
      win.CSS.highlights.set(MARK, new win.Highlight(range))
    },
    unmark: () => { try { frame()?.CSS?.highlights?.delete(MARK) } catch {} },
    ensureVisible: async sentence => {
      for (let tries = 0; tries < 8; tries++) {
        const win = frame(), range = rangeOf(sentence)
        if (!win || !range) return
        const { visible, after } = inView(range)
        if (visible) return
        await step(after ? 1 : -1)
        await new Promise(done => setTimeout(done, 200))
      }
    },
    nextChapter: async () => {
      const here = navigator.currentLocator?.href?.split('#')[0]
      const next = order[order.findIndex(link => link.href === here) + 1]
      const before = frame()?.document
      if (!here || !next) return false
      await new Promise(resolve => navigator.go(Locator.deserialize({ href: next.href, type: next.type || 'application/xhtml+xml', locations: { progression: 0 } }), false, resolve))
      for (let waited = 0; waited < 6000; waited += 50) {
        const doc = frame()?.document
        if (doc && doc !== before && doc.body?.childElementCount) return true
        await new Promise(done => setTimeout(done, 50))
      }
      return false
    },
    onState: () => {
      paint()
      if (player.state === 'playing' && globalThis.MediaMetadata && globalThis.navigator?.mediaSession) {
        globalThis.navigator.mediaSession.metadata = new MediaMetadata({ title: title(), artist: 'BoboBooks narration' })
      }
    },
    onError: error => { paint(); notify(error?.message || 'Narration stopped.') },
  })

  button.hidden = false
  options.hidden = false
  button.onclick = () => player.toggle()
  const voiceSelect = $('#narration-voice'), speedSelect = $('#narration-speed')
  // Voices you made come first, then the built-in ones.
  const option = voice => `<option value="${voice.id}">${voice.name.replace(/</g, '&lt;')}${voice.language === 'dutch' ? ' (Dutch)' : ''}</option>`
  const mine = (status.voices || []).filter(voice => voice.custom), builtIn = (status.voices || []).filter(voice => !voice.custom)
  voiceSelect.innerHTML = (mine.length ? `<optgroup label="Your voices">${mine.map(option).join('')}</optgroup>` : '') + `<optgroup label="Built in">${builtIn.map(option).join('')}</optgroup>`
  const known = id => (status.voices || []).some(voice => voice.id === id)
  voiceSelect.value = known(player.voice) ? player.voice : status.voice
  if (player.voice !== voiceSelect.value) player.setVoice(voiceSelect.value)
  speedSelect.innerHTML = narrationRates.map(rate => `<option value="${rate}">${rate}×</option>`).join('')
  speedSelect.value = String(player.rate)
  options.textContent = `${player.rate}×`
  options.onclick = () => dialog.showModal()
  $('#close-narration').onclick = () => dialog.close()
  voiceSelect.onchange = () => player.setVoice(voiceSelect.value)
  speedSelect.onchange = () => { player.setRate(Number(speedSelect.value)); options.textContent = `${player.rate}×` }
  paint()
  return { player, dialog }
}
