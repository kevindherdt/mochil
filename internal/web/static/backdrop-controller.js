/** Backgrounds behind the app. They are painted from the palette's own colours (see backdrops.css), so any palette can wear any of them. */
export const BACKDROPS = [
  ['', 'Automatic (Glow with Espresso and Kiln, otherwise none)'],
  ['none', 'None · flat colour'],
  ['glow', 'Glow · amber and violet light'],
  ['spines', 'Book spines · faded, drifting'],
  ['aurora', 'Aurora · soft colour clouds'],
  ['dawn', 'Dawn · light from above'],
  ['paper', 'Ruled paper · notebook lines'],
  ['mist', 'Mist · quiet and light'],
]
const KEY = 'bobobooks-backdrop'
const known = new Set(BACKDROPS.map(([value]) => value))

export function resolveBackdrop(choice, palette) {
  const picked = known.has(choice) ? choice : ''
  if (picked) return picked
  const warm = ['bobobooks', 'kiln', 'ember', 'twilight']
  return warm.includes(palette) ? 'glow' : 'none'
}

export function mountBackdrop(document, root, storage) {
  const read = () => { try { const v = storage?.getItem(KEY) || ''; return known.has(v) ? v : '' } catch { return '' } }
  let choice = read()
  const apply = () => { root.dataset.backdrop = resolveBackdrop(choice, root.dataset.palette) }
  if (!document.querySelector('#theme-backdrop')) {
    const options = BACKDROPS.map(([value, label]) => `<option value="${value}">${label}</option>`).join('')
    document.querySelector('#theme-mode')?.closest('label')?.insertAdjacentHTML('afterend',
      `<label>Background<select id="theme-backdrop" autocomplete="off">${options}</select></label><small>Drawn from the theme's own colours, so it follows the palette and light or dark.</small>`)
  }
  const select = document.querySelector('#theme-backdrop')
  if (select) {
    select.value = choice
    // Browsers may restore an old value into a script-made control once the page has loaded (after an update or reload); the stored choice is the truth.
    const show = () => { select.value = choice }
    const view = document.defaultView
    view?.addEventListener('load', show, { once: true })
    view?.addEventListener('pageshow', show)
    select.addEventListener('change', () => {
      choice = known.has(select.value) ? select.value : ''
      try { storage?.setItem(KEY, choice) } catch { /* private window */ }
      apply()
    })
  }
  // The palette can change after this runs, so the automatic choice is re-resolved when it does.
  new MutationObserver(apply).observe(root, { attributes: true, attributeFilter: ['data-palette'] })
  apply()
}
