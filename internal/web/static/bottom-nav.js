// Phone-only bottom tabs: Home plus the first libraries, the rest under "More". A mirror of the Home/library <select>, which stays the one source of truth.
const MAX_TABS = 4

/** Which options become tabs and which go under More. The selected one is always shown as a tab. */
export function bottomNavTabs(options, selected, max = MAX_TABS) {
  if (options.length <= max + 1) return { tabs: options, more: [] }
  let tabs = options.slice(0, max)
  if (!tabs.some(option => option.value === selected)) {
    const current = options.find(option => option.value === selected)
    if (current) tabs = [...options.slice(0, max - 1), current]
  }
  return { tabs, more: options.filter(option => !tabs.includes(option)) }
}

export function mountBottomNav({ document, select, MutationObserverClass = globalThis.MutationObserver }) {
  if (!select || document.querySelector('.bottom-nav')) return null
  const nav = document.createElement('nav')
  nav.className = 'bottom-nav'
  nav.setAttribute('aria-label', 'Home and libraries')
  document.body.append(nav)
  document.body.classList.add('has-bottom-nav')

  const go = value => { select.value = value; select.dispatchEvent(new document.defaultView.Event('change', { bubbles: true })) }
  function render() {
    const options = [...select.options].map(option => ({ value: option.value, label: option.textContent }))
    const { tabs, more } = bottomNavTabs(options, select.value)
    const button = (value, label, current) => { const b = document.createElement('button'); b.type = 'button'; b.dataset.value = value; b.textContent = label; if (current) b.setAttribute('aria-current', 'page'); return b }
    const buttons = tabs.map(option => button(option.value, option.label, option.value === select.value))
    if (more.length) {
      const menu = document.createElement('details'); menu.className = 'bottom-nav-more'
      const summary = document.createElement('summary'); summary.textContent = 'More'
      const list = document.createElement('div')
      list.append(...more.map(option => button(option.value, option.label, false)))
      menu.append(summary, list)
      buttons.push(menu)
    }
    nav.replaceChildren(...buttons)
  }
  nav.addEventListener('click', event => {
    const target = event.target.closest('button[data-value]')
    if (!target) return
    nav.querySelector('details')?.removeAttribute('open')
    go(target.dataset.value)
  })
  select.addEventListener('change', render)
  if (MutationObserverClass) new MutationObserverClass(render).observe(select, { childList: true })
  render()
  return { render }
}
