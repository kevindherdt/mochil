// The dock: a phone's places, always within thumb reach. It answers the same question the masthead does --
// where am I, where can I go -- without spending a row at the top of a small screen on it.
//
// Navigation goes through the shelf menu (#filters) instead of calling four controllers: that menu already knows
// how to open a library, Home, Settings, the wiki and the chat page, and it is the path the rest of the app has
// always used. Calling controllers directly is how Settings and Activity ended up as dead buttons here.
const PLACES = [
  ['home', 'Home', '__home__', '<path d="M4 11 12 4l8 7v9h-5v-6H9v6H4z" />'],
  ['library', 'Library', '', '<path d="M5 5h4v14H5zM11 5h4v14h-4zM17 6l3 13-3 1-3-13z" />'],
  ['hermes', 'Lyana', '__hermes__', '<path d="M12 3l2.2 6.3L21 12l-6.8 2.7L12 21l-2.2-6.3L3 12l6.8-2.7z" />'],
  ['notes', 'Notes', '__notes__', '<path d="M6 3h9l4 4v14H6z" /><path d="M9 12h7M9 16h5" />'],
  ['settings', 'Settings', '__settings__', '<path d="M4 7h10M18 7h2M4 17h2M10 17h10" /><circle cx="16" cy="7" r="2" /><circle cx="8" cy="17" r="2" />'],
]

/** Which places the dock has. Lyana is not part of the product: without the module (or without a chat page to
 *  open) the dock stays four buttons and never advertises something that is not there. */
export function dockPlaces({ hermes = false } = {}) {
  return PLACES.filter(([id]) => id !== 'hermes' || hermes)
}

/**
 * How far the bottom of the layout viewport sits below what the reader can actually see. Chrome on Android keeps
 * the toolbar outside the visual viewport, so a bar pinned to `bottom: 0` floats above the screen edge while the
 * toolbar is showing and snaps to it once it collapses -- which reads as the dock "moving up" at the top of a page.
 */
export function dockLift(innerHeight, viewport) {
  if (!viewport || typeof innerHeight !== 'number') return 0
  const height = Number(viewport.height) || innerHeight
  const offset = Number(viewport.offsetTop) || 0
  const lift = innerHeight - (height + offset)
  return lift > 0.5 ? Math.round(lift) : 0
}

export function createDock({ document: doc = globalThis.document, window: win = globalThis.window, places = dockPlaces(), getView, getLibrary, notesLibrary = () => '', notesShelves = () => [] }) {
  if (!doc) return { sync() {}, setVisible() {}, measure() {}, setPlaces() {} }
  const nav = doc.getElementById('dock')
  if (!nav) return { sync() {}, setVisible() {}, measure() {}, setPlaces() {} }

  let current = places
  const markup = (list) => list.map(([id, label, , icon]) => `
    <button type="button" class="dock-place" data-dock="${id}" aria-label="${label}">
      <svg viewBox="0 0 24 24" aria-hidden="true">${icon}</svg>
      <span>${label}</span>
    </button>`
  ).join('')

  nav.innerHTML = markup(current)

  /** Open a place through the shelf menu, which owns every one of these routes. */
  function open(value) {
    const select = doc.getElementById('filters')
    if (!select) return false
    select.value = value
    select.dispatchEvent(new Event('change', { bubbles: true }))
    return true
  }

  /** Notes, when there is more than one vault to choose from: a short list rather than a guess. */
  function openNotes() {
    const shelves = notesShelves() || []
    const existing = doc.getElementById('dock-notes-picker')
    // A second tap closes the list; it must not also open the first vault behind it.
    if (existing) { existing.remove(); return }
    if (shelves.length <= 1) {
      open(shelves[0]?.[0] || notesLibrary() || '')
      return
    }
    const picker = doc.createElement('div')
    picker.id = 'dock-notes-picker'
    picker.className = 'dock-picker'
    picker.setAttribute('role', 'menu')
    picker.innerHTML = shelves.map(([id, name]) => `<button type="button" role="menuitem" data-shelf="${id}">${name}</button>`).join('')
    picker.addEventListener('click', (event) => {
      const choice = event.target.closest('[data-shelf]')
      if (!choice) return
      open(choice.dataset.shelf)
      picker.remove()
      sync()
    })
    nav.before(picker)
  }

  nav.addEventListener('click', (event) => {
    const button = event.target.closest('[data-dock]')
    if (!button) return
    const place = current.find(([id]) => id === button.dataset.dock)
    if (!place) return
    if (button.dataset.dock === 'notes') { openNotes(); return }
    let value = place[2]
    if (button.dataset.dock === 'library') value = getLibrary?.() || 'books'
    if (open(value)) sync()
  })

  function sync() {
    const view = getView?.() ?? 'dashboard'
    const here = view === 'library' ? 'library' : view === 'settings' ? 'settings' : 'home'
    for (const button of nav.querySelectorAll('[data-dock]')) {
      const active = button.dataset.dock === here
      button.classList.toggle('is-current', active)
      button.setAttribute('aria-current', active ? 'page' : 'false')
    }
    // The library button points at whatever shelf the reader was last in, so it is one tap back, not a menu.
    const library = nav.querySelector('[data-dock="library"]')
    const shelf = getLibrary?.()
    if (library) library.setAttribute('aria-label', shelf ? `Library, ${shelf}` : 'Library')
  }

  // The player bar is placed on the dock's top edge, so the dock publishes its own height rather than anyone
  // guessing a number that drifts the moment the safe-area inset changes.
  function stickToViewport() {
    const lift = dockLift(win.innerHeight, win.visualViewport)
    nav.style.setProperty('--dock-lift', `${lift}px`)
    // The player rests on the dock's top edge, so it needs the same lift.
    doc.documentElement.style.setProperty('--dock-lift', `${lift}px`)
  }

  function measure() {
    const height = nav.hidden ? 0 : Math.round(nav.getBoundingClientRect().height)
    doc.documentElement.style.setProperty('--dock-h', `${height}px`)
  }

  function setVisible(visible) {
    nav.hidden = !visible
    measure()
  }

  if (typeof ResizeObserver !== 'undefined') new ResizeObserver(measure).observe(nav)

  // Keep the bar on the visible bottom edge while the browser's toolbar slides in and out.
  win?.visualViewport?.addEventListener('resize', stickToViewport)
  win?.visualViewport?.addEventListener('scroll', stickToViewport)
  win?.addEventListener('resize', stickToViewport)
  stickToViewport()

  /** A module can be switched on after boot (the availability check is a request), so the places can change. */
  function setPlaces(list) {
    current = list
    nav.innerHTML = markup(current)
    sync()
    measure()
  }

  sync()
  measure()
  return { sync, setVisible, measure, setPlaces }
}

/** Wire the dock to the app: which places exist, and when a phone shows it at all. */
export function mountDock({ hermes = false, notesLibrary, notesShelves, getView, getLibrary, window: win = globalThis.window }) {
  const dock = createDock({ places: dockPlaces({ hermes }), getView, getLibrary, notesLibrary, notesShelves, window: win })
  const phones = win.matchMedia('(max-width: 760px)')
  dock.setVisible(phones.matches)
  phones.addEventListener('change', (event) => dock.setVisible(event.matches))
  return dock
}
