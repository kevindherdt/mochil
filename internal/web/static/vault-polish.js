// "Polish" on a wiki note: Hermes tidies the formatting, you see exactly what would change, and nothing is saved until
// you press Apply. Loaded only when a note opens for someone who can edit it.
import { diffLines, foldUnchanged, countChanges } from './line-diff.js?v=1'

const sparkle = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m12 3 1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8zM19 16l.8 2.2L22 19l-2.2.8L19 22l-.8-2.2L16 19l2.2-.8z"/></svg>'

let styled = false
function ensureStyles(doc) {
  if (styled) return
  styled = true
  const link = doc.createElement('link')
  link.rel = 'stylesheet'
  link.href = '/assets/vault-polish.css?v=1'
  doc.head.append(link)
}

async function polishAvailable(fetchImpl) {
  try {
    const response = await fetchImpl('/api/hermes/status')
    if (!response.ok) return false // not an administrator, or the Hermes module is off
    const status = await response.json()
    return status.configured === true && status.features?.polish !== false
  } catch { return false }
}

export async function mountVaultPolish({ pane, item, requestJSON, onDone, fetchImpl = (...args) => fetch(...args), document: doc = pane.ownerDocument }) {
  const actions = pane.querySelector('.vault-page-actions')
  if (!actions || actions.querySelector('[data-vault-polish]')) return null
  if (!(await polishAvailable(fetchImpl)) || !actions.isConnected) return null
  const button = doc.createElement('button')
  button.type = 'button'
  button.dataset.vaultPolish = ''
  button.title = 'Format and polish this note with Hermes. You review the changes first.'
  button.innerHTML = `${sparkle}<span>Polish</span>`
  actions.prepend(button)
  button.addEventListener('click', () => openPanel({ doc, item, requestJSON, onDone }))
  return button
}

function openPanel({ doc, item, requestJSON, onDone }) {
  ensureStyles(doc)
  const overlay = doc.createElement('div')
  overlay.className = 'polish-overlay'
  overlay.setAttribute('role', 'dialog')
  overlay.setAttribute('aria-modal', 'true')
  overlay.setAttribute('aria-label', 'Polish note')
  const card = doc.createElement('div')
  card.className = 'polish-card'
  const head = doc.createElement('header')
  const title = doc.createElement('strong')
  title.textContent = `Polish “${item.title}”`
  const close = doc.createElement('button')
  close.type = 'button'
  close.className = 'polish-close'
  close.setAttribute('aria-label', 'Close')
  close.textContent = '×'
  head.append(title, close)
  const body = doc.createElement('div')
  body.className = 'polish-body'
  body.setAttribute('aria-live', 'polite')
  const foot = doc.createElement('footer')
  card.append(head, body, foot)
  overlay.append(card)
  doc.body.append(overlay)

  const controller = new AbortController()
  const shut = () => { clearInterval(clock); controller.abort(); doc.removeEventListener('keydown', onKey); overlay.remove() }
  const onKey = event => { if (event.key === 'Escape') shut() }
  doc.addEventListener('keydown', onKey)
  close.onclick = shut
  overlay.addEventListener('click', event => { if (event.target === overlay) shut() })

  const buttons = (...items) => {
    foot.replaceChildren(...items.map(([label, handler, primary]) => {
      const b = doc.createElement('button')
      b.type = 'button'
      b.textContent = label
      if (primary) b.className = 'polish-primary'
      b.onclick = handler
      return b
    }))
  }
  const say = (text, kind = '') => { const p = doc.createElement('p'); p.textContent = text; if (kind) p.className = kind; body.replaceChildren(p) }

  let clock = null
  async function run() {
    say('Hermes is tidying the note. On a small model this can take several minutes; you can keep this open.')
    const started = Date.now()
    clock = setInterval(() => { if (overlay.isConnected) say(`Hermes is tidying the note… ${Math.round((Date.now() - started) / 1000)} s. On a small model this can take several minutes.`) }, 1000)
    buttons(['Cancel', shut])
    try {
      const { data } = await requestJSON('/api/hermes/polish', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ library: item.library_id, page: item.id }), signal: controller.signal,
      })
      clearInterval(clock)
      if (!overlay.isConnected) return
      // The reply starts before Hermes has answered (to keep the connection alive), so a late failure arrives in the body.
      if (data?.error) throw new Error(data.error)
      show(data)
    } catch (error) {
      clearInterval(clock)
      if (error.name === 'AbortError' || !overlay.isConnected) return
      say(error.message || 'Could not polish this note.', 'polish-error')
      buttons(['Close', shut], ['Try again', run, true])
    }
  }

  function show(data) {
    if (data.same) { say('Nothing to change: this note already looks tidy.'); buttons(['Close', shut]); return }
    const ops = diffLines(data.original, data.proposal)
    const { added, removed } = countChanges(ops)
    const summary = doc.createElement('p')
    summary.className = 'polish-summary'
    summary.textContent = `${added} line${added === 1 ? '' : 's'} added, ${removed} removed. Nothing is saved until you press Apply.`
    const parts = [summary]
    if (data.lost?.length) {
      const warning = doc.createElement('div')
      warning.className = 'polish-warning'
      const lead = doc.createElement('strong')
      lead.textContent = 'Check this before applying: these were in your note but are missing or changed in the result.'
      const list = doc.createElement('ul')
      for (const line of data.lost) { const li = doc.createElement('li'); li.textContent = line; list.append(li) }
      warning.append(lead, list)
      parts.push(warning)
    }
    const pre = doc.createElement('pre')
    pre.className = 'polish-diff'
    pre.tabIndex = 0
    for (const op of foldUnchanged(ops)) {
      const row = doc.createElement('span')
      row.className = `polish-line polish-${op.type}`
      row.textContent = op.type === 'fold' ? `… ${op.count} unchanged line${op.count === 1 ? '' : 's'} …` : `${op.type === 'add' ? '+' : op.type === 'del' ? '−' : ' '} ${op.text}`
      pre.append(row)
    }
    parts.push(pre)
    body.replaceChildren(...parts)
    const apply = async () => {
      buttons(['Saving…', () => {}, true])
      try {
        await requestJSON(`/api/vaults/${encodeURIComponent(item.library_id)}/pages/${encodeURIComponent(item.id)}`, {
          method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ revision: data.revision, content: data.proposal }),
        })
        shut()
        onDone?.()
      } catch (error) {
        say(error.message || 'Could not save.', 'polish-error')
        buttons(['Close', shut])
      }
    }
    buttons(['Discard', shut], [data.lost?.length ? 'Apply anyway' : 'Apply', apply, true])
  }

  run()
}
