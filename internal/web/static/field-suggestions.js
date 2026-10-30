// Type-ahead for a text field: as letters are typed, names that contain them are listed with how many books use
// each, so a near-duplicate spelling shows up next to the right one. Arrow keys and Enter pick, Escape closes.
// Names that begin with what was typed come before names that only contain it; each group keeps its order.
export function startsWithFirst(items, text) {
  const start = text.toLowerCase()
  return [...items.filter(item => item.name.toLowerCase().startsWith(start)), ...items.filter(item => !item.name.toLowerCase().startsWith(start))]
}

export function attachSuggestions({ input, fetchItems, delay = 150, document = input.ownerDocument }) {
  const list = document.createElement('ul')
  list.className = 'field-suggestions'
  list.setAttribute('role', 'listbox')
  list.hidden = true
  input.setAttribute('autocomplete', 'off')
  input.setAttribute('role', 'combobox')
  input.setAttribute('aria-expanded', 'false')
  input.parentElement.append(list)
  let timer = 0, serial = 0, active = -1

  const close = () => { list.hidden = true; list.replaceChildren(); active = -1; input.setAttribute('aria-expanded', 'false') }
  const mark = index => {
    active = index
    ;[...list.children].forEach((item, at) => item.setAttribute('aria-selected', String(at === index)))
  }
  const pick = name => { input.value = name; close(); input.dispatchEvent(new Event('input', { bubbles: true })) }
  const show = items => {
    list.replaceChildren(...items.map(({ name, count }) => {
      const item = document.createElement('li')
      item.setAttribute('role', 'option')
      const label = document.createElement('span'); label.textContent = name
      const total = document.createElement('small'); total.textContent = String(count)
      item.append(label, total)
      // pointerdown, not click: the field must not lose focus (and close the list) before the choice lands
      item.addEventListener('pointerdown', event => { event.preventDefault(); pick(name) })
      return item
    }))
    list.hidden = items.length === 0
    input.setAttribute('aria-expanded', String(items.length > 0))
    active = -1
  }
  const refresh = () => {
    clearTimeout(timer)
    const text = input.value.trim()
    if (!text) return close()
    timer = setTimeout(async () => {
      const mine = ++serial
      let items = []
      try { items = await fetchItems(text) } catch { /* no suggestions is fine */ }
      if (mine === serial && document.activeElement === input) show(startsWithFirst(items.filter(item => item.name.toLowerCase() !== text.toLowerCase() || items.length > 1), text))
    }, delay)
  }
  input.addEventListener('input', refresh)
  input.addEventListener('blur', () => { serial++; clearTimeout(timer); setTimeout(close, 0) })
  input.addEventListener('keydown', event => {
    if (list.hidden) return
    const count = list.children.length
    if (event.key === 'ArrowDown') { event.preventDefault(); mark((active + 1) % count) }
    else if (event.key === 'ArrowUp') { event.preventDefault(); mark((active - 1 + count) % count) }
    else if (event.key === 'Enter' && active >= 0) { event.preventDefault(); pick(list.children[active].firstChild.textContent) }
    else if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close() } // the first Escape closes the list, not the dialog around it
  })
  return { close }
}
