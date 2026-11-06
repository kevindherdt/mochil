// "File names" on an album header (administrators only): shows how the album's files would be named from their tags.
// It only shows; nothing is renamed. Loaded when the music view opens; it adds the button itself when an album opens.
let admin = null // a promise, so every header after the first reuses one check
const isAdmin = () => (admin ||= fetch('/api/hermes/status').then(response => response.ok).catch(() => false))

function ensureStyles() {
  if (document.querySelector('link[data-names-css]')) return
  const link = document.createElement('link')
  link.rel = 'stylesheet'
  link.href = '/assets/vault-polish.css?v=3'
  link.dataset.namesCss = ''
  document.head.append(link)
}

async function openPanel(library, groupId) {
  ensureStyles()
  const overlay = document.createElement('div')
  overlay.className = 'polish-overlay'
  overlay.setAttribute('role', 'dialog')
  overlay.setAttribute('aria-modal', 'true')
  overlay.setAttribute('aria-label', 'File names')
  overlay.innerHTML = '<div class="polish-card"><header><strong>File names</strong><button type="button" class="polish-close" aria-label="Close">×</button></header><div class="polish-body" aria-live="polite"><p>Reading the tags…</p></div></div>'
  document.body.append(overlay)
  const close = () => { document.removeEventListener('keydown', onKey); overlay.remove() }
  const onKey = event => { if (event.key === 'Escape') close() }
  document.addEventListener('keydown', onKey)
  overlay.addEventListener('click', event => { if (event.target === overlay || event.target.closest('.polish-close')) close() })
  const body = overlay.querySelector('.polish-body')
  const say = text => { const p = document.createElement('p'); p.textContent = text; body.replaceChildren(p) }
  let plan
  try {
    const response = await fetch(`/api/hermes/music-names?library=${encodeURIComponent(library)}&group_id=${encodeURIComponent(groupId)}`)
    if (!response.ok) throw new Error('Could not read this album.')
    plan = await response.json()
  } catch (error) { say(error.message); return }
  const summary = document.createElement('p')
  summary.textContent = `${plan.change} would be renamed, ${plan.same} already named this way, ${plan.problem} cannot be named from their tags. Nothing is renamed: this only shows what a rename would do.`
  const list = document.createElement('ul')
  list.className = 'names-list'
  for (const track of plan.tracks) {
    const item = document.createElement('li')
    item.className = `names-${track.status}`
    const from = document.createElement('div')
    from.className = 'names-from'
    from.textContent = track.from
    const to = document.createElement('div')
    to.className = 'names-to'
    to.textContent = track.status === 'change' ? `→ ${track.to}` : track.status === 'same' ? '✓ already named this way' : `✕ ${track.problem}`
    item.append(from, to)
    list.append(item)
  }
  body.replaceChildren(summary, list)
}

function addButtons() {
  for (const actions of document.querySelectorAll('.music-group-heading.featured .music-group-actions')) {
    if (actions.querySelector('[data-music-names]')) continue
    let link
    try { link = new URL(actions.querySelector('a[href*="audio-group-download"]')?.href || '', location.href) } catch { continue }
    const library = link.searchParams.get('library')
    const groupId = link.searchParams.get('group_id')
    if (!library || !groupId) continue
    isAdmin().then(allowed => {
      if (!allowed || !actions.isConnected || actions.querySelector('[data-music-names]')) return
      const button = document.createElement('button')
      button.type = 'button'
      button.dataset.musicNames = ''
      button.textContent = 'File names'
      button.title = 'See how these files would be named from their tags. Nothing is renamed.'
      button.addEventListener('click', () => openPanel(library, groupId))
      actions.append(button)
    })
  }
}

let installed = false
export function installMusicNames() {
  if (installed || typeof MutationObserver === 'undefined' || typeof document === 'undefined') return
  installed = true
  new MutationObserver(addButtons).observe(document.body, { childList: true, subtree: true })
  addButtons()
}
