// Settings → Modules → Narration voices: the voices the reader can read with.
// A voice is made from a short recording of someone speaking, either uploaded
// or recorded here. Everything stays on this server.
const escapeHTML = value => String(value).replace(/[&<>"']/g, ch => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[ch])
const SAMPLE = { english: 'Hello! This is how I sound when I read your books aloud.', dutch: 'Hallo! Zo klink ik wanneer ik je boeken voorlees.' }
const MAX_RECORDING_SECONDS = 30
const LANGUAGE = { english: 'English', dutch: 'Dutch' }

export const describeVoice = voice =>
  [LANGUAGE[voice.language] || 'English', voice.seconds ? `${Math.round(voice.seconds)} s recording` : ''].filter(Boolean).join(' · ')

export function voiceRowsHTML(voices) {
  if (!voices.length) return '<p class="nv-empty">No saved voices yet. Make one below from a short recording.</p>'
  return voices.map(voice => `<div class="nv-row" data-voice="${escapeHTML(voice.id)}"><div><strong>${escapeHTML(voice.name)}</strong><small>${escapeHTML(describeVoice(voice))}</small></div><div class="nv-actions"><button type="button" data-action="listen">Recording</button><button type="button" data-action="try">Try voice</button><button type="button" data-action="rename">Rename</button><button type="button" data-action="delete">Delete</button></div></div>`).join('')
}

const formHTML = `<details class="nv-new"><summary>Make a new voice</summary>
  <form id="nv-form" class="nv-form">
    <label>Name<input id="nv-name" maxlength="80" autocomplete="off" required></label>
    <label>Language<select id="nv-language"><option value="english">English</option><option value="dutch">Dutch</option></select></label>
    <div class="nv-source">
      <label class="nv-file">Upload a recording<input id="nv-file" type="file" accept="audio/*,video/webm"></label>
      <button type="button" id="nv-record">Record</button><span id="nv-timer" aria-live="off"></span>
    </div>
    <audio id="nv-preview" controls hidden></audio>
    <p class="nv-hint">Use 3 to 30 seconds of clear, continuous speech; 10 to 20 is a good start. Read it the way you want the voice to sound.</p>
    <button type="submit" class="primary" id="nv-create">Create voice</button>
  </form></details>`

export function createNarrationVoices({ document, $, fetchImpl = fetch, mediaDevices = globalThis.navigator?.mediaDevices }) {
  let root
  let recorded = null
  let recorder = null
  let timer = null
  const player = new Audio()

  function mount() {
    if (root) return root
    const panel = document.querySelector('[data-settings-panel="modules"]')
    if (!panel) return null
    root = document.createElement('div')
    root.className = 'system-card nv'
    root.id = 'narration-voices'
    root.hidden = true
    panel.append(root)
    root.addEventListener('click', onClick)
    root.addEventListener('submit', onSubmit)
    return root
  }

  const say = message => { const line = root?.querySelector('#nv-status'); if (line) line.textContent = message }
  const busy = on => root?.querySelectorAll('button').forEach(button => { button.disabled = on })

  async function readError(response) {
    return (await response.text().catch(() => '')).trim() || `The server answered ${response.status}.`
  }

  async function refresh() {
    const response = await fetchImpl('/api/narration/status', { credentials: 'same-origin' }).catch(() => null)
    if (!response?.ok) { root.hidden = true; return }
    const status = await response.json()
    root.hidden = false
    if (!status.available) {
      root.innerHTML = '<header><h3>Narration voices</h3></header><p class="nv-empty">The voice runtime is not installed on this server yet, so there is nothing to read with. See docs/NARRATION.md.</p>'
      return
    }
    root.innerHTML = `<header><h3>Narration voices</h3><p>Voices you made from recordings. They also appear in the reader's Read aloud menu.</p></header>${status.voices.filter(voice => voice.custom).length > 8 ? '<input id="nv-filter" type="search" placeholder="Find a voice" aria-label="Find a voice" autocomplete="off">' : ''}<div class="nv-list">${voiceRowsHTML(status.voices.filter(voice => voice.custom))}</div>${formHTML}<p id="nv-status" role="status"></p>`
    root.querySelector('#nv-filter')?.addEventListener('input', event => {
      const wanted = event.target.value.trim().toLowerCase()
      for (const row of root.querySelectorAll('.nv-row')) row.hidden = wanted && !row.querySelector('strong').textContent.toLowerCase().includes(wanted)
    })
    root.querySelector('#nv-file').addEventListener('change', event => {
      recorded = null
      const file = event.target.files[0]
      const preview = root.querySelector('#nv-preview')
      preview.hidden = !file
      if (file) preview.src = URL.createObjectURL(file)
    })
  }

  async function play(url, options) {
    try {
      player.pause()
      const response = await fetchImpl(url, { credentials: 'same-origin', ...options })
      if (!response.ok) throw new Error(await readError(response))
      player.src = URL.createObjectURL(await response.blob())
      await player.play()
      say('')
    } catch (error) { say(error.message) }
  }

  async function onClick(event) {
    const button = event.target.closest('button')
    if (!button) return
    if (button.id === 'nv-record') return toggleRecording(button)
    const row = button.closest('.nv-row')
    if (!row) return
    const id = row.dataset.voice
    const name = row.querySelector('strong').textContent
    const language = row.querySelector('small').textContent.startsWith('Dutch') ? 'dutch' : 'english'
    if (button.dataset.action === 'listen') { say('Playing the original recording…'); await play(`/api/narration/voices/${id}/sample`) }
    if (button.dataset.action === 'try') {
      say('Preparing a sample… the first one can take a few seconds.')
      busy(true)
      await play('/api/narration/speak', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ text: SAMPLE[language], voice: id }) })
      busy(false)
    }
    if (button.dataset.action === 'rename') {
      const next = globalThis.prompt?.('Name for this voice', name)
      if (!next || next.trim() === name) return
      const response = await fetchImpl(`/api/narration/voices/${id}`, { method: 'PATCH', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: next }) })
      if (!response.ok) return say(await readError(response))
      await refresh()
    }
    if (button.dataset.action === 'delete') {
      if (!globalThis.confirm?.(`Delete the voice “${name}”? Books it was reading will use another voice.`)) return
      const response = await fetchImpl(`/api/narration/voices/${id}`, { method: 'DELETE', credentials: 'same-origin' })
      if (!response.ok) return say(await readError(response))
      await refresh()
    }
  }

  async function toggleRecording(button) {
    if (recorder) { recorder.stop(); return }
    if (!mediaDevices?.getUserMedia || !globalThis.MediaRecorder) return say('This browser cannot record audio. Upload a recording instead.')
    let stream
    try { stream = await mediaDevices.getUserMedia({ audio: true }) } catch { return say('Microphone access was not allowed.') }
    const chunks = []
    recorder = new MediaRecorder(stream)
    recorder.ondataavailable = event => chunks.push(event.data)
    recorder.onstop = () => {
      stream.getTracks().forEach(track => track.stop())
      clearInterval(timer)
      recorded = new Blob(chunks, { type: recorder.mimeType || 'audio/webm' })
      recorder = null
      button.textContent = 'Record again'
      root.querySelector('#nv-file').value = ''
      const preview = root.querySelector('#nv-preview')
      preview.src = URL.createObjectURL(recorded)
      preview.hidden = false
    }
    recorder.start()
    const began = Date.now()
    button.textContent = 'Stop'
    timer = setInterval(() => {
      const seconds = Math.floor((Date.now() - began) / 1000)
      root.querySelector('#nv-timer').textContent = `${seconds} s`
      if (seconds >= MAX_RECORDING_SECONDS) recorder?.stop()
    }, 250)
  }

  async function onSubmit(event) {
    event.preventDefault()
    const file = root.querySelector('#nv-file').files[0] || recorded
    if (!file) return say('Upload or record a sample first.')
    const form = new FormData()
    form.set('name', root.querySelector('#nv-name').value)
    form.set('language', root.querySelector('#nv-language').value)
    form.set('file', file, file.name || 'recording.webm')
    busy(true)
    say('Making the voice… this takes up to half a minute the first time.')
    try {
      const response = await fetchImpl('/api/narration/voices', { method: 'POST', credentials: 'same-origin', body: form })
      if (!response.ok) throw new Error(await readError(response))
      recorded = null
      await refresh()
      say('Voice saved. Use “Try voice” to hear it.')
    } catch (error) { busy(false); say(error.message) }
  }

  return {
    /** Shows the panel when the Narration module is running on the server. */
    async load(modules) {
      const narration = (modules || []).find(module => module.id === 'narration')
      if (!mount()) return
      if (!narration?.enabled) { root.hidden = true; return }
      await refresh()
    },
  }
}
