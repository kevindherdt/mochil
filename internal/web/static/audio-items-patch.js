// Puts new markup on the shelf. Music Discover is rebuilt on every state change (playing a song moves it into
// "Recently played"), and replacing all of it reloads every cover on the page. Here only the sections whose markup
// changed are swapped, so the rest keep their covers, their sideways scroll position and their open menus.
const signatures = new WeakMap() // the markup a section was built from; the page itself changes it (covers load, fade in)

// changedSections says which sections differ, or null when the shape changed and everything must be replaced.
export function changedSections(before, after) {
  if (before.length !== after.length) return null
  return after.flatMap((signature, index) => (signature === before[index] ? [] : [index]))
}

const discovery = element => !!element?.classList?.contains('music-discovery')

export function patchItems(container, html) {
  const template = container.ownerDocument.createElement('template')
  template.innerHTML = html
  const old = container.firstElementChild, fresh = template.content.firstElementChild
  if (container.childElementCount === 1 && template.content.childElementCount === 1 && discovery(old) && discovery(fresh)) {
    const fresher = [...fresh.children], older = [...old.children]
    const changed = changedSections(older.map(section => signatures.get(section)), fresher.map(section => section.outerHTML))
    if (changed) {
      for (const index of changed) { signatures.set(fresher[index], fresher[index].outerHTML); older[index].replaceWith(fresher[index]) }
      return
    }
  }
  container.innerHTML = html
  if (discovery(container.firstElementChild)) for (const section of container.firstElementChild.children) signatures.set(section, section.outerHTML)
}
