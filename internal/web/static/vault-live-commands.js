// Formatting commands for the wiki editor, as plain transaction specs over an
// EditorState so they work from buttons and from keys, and can be tested alone.

/** Wraps the selection in `before`/`after`, or removes them when already there. */
export function toggleWrap(state, before, after, placeholder = '') {
  const { from, to } = state.selection.main
  const outerFrom = from - before.length, outerTo = to + after.length
  if (outerFrom >= 0 && outerTo <= state.doc.length && state.sliceDoc(outerFrom, from) === before && state.sliceDoc(to, outerTo) === after) {
    return { changes: [{ from: outerFrom, to: from }, { from: to, to: outerTo }], selection: { anchor: outerFrom, head: to - before.length } }
  }
  const selected = state.sliceDoc(from, to) || placeholder
  const start = from + before.length
  return { changes: { from, to, insert: `${before}${selected}${after}` }, selection: { anchor: start, head: start + selected.length } }
}

/** Adds `prefix` to every selected line, or removes it when all of them have it. */
export function toggleLinePrefix(state, prefix) {
  const { from, to } = state.selection.main
  const first = state.doc.lineAt(from).number, last = state.doc.lineAt(to).number
  const lines = []
  for (let number = first; number <= last; number++) lines.push(state.doc.line(number))
  const all = lines.every(line => line.text.startsWith(prefix))
  const changes = lines.map(line => all ? { from: line.from, to: line.from + prefix.length } : { from: line.from, insert: prefix })
  return { changes }
}

/** `[selected](url)` with the address selected, ready to type. */
export function insertLink(state) {
  const { from, to } = state.selection.main
  const label = state.sliceDoc(from, to) || 'link'
  const urlStart = from + label.length + 3
  return { changes: { from, to, insert: `[${label}](url)` }, selection: { anchor: urlStart, head: urlStart + 3 } }
}

export const formatTools = [
  { id: 'bold', label: 'Bold', key: 'Mod-b', run: state => toggleWrap(state, '**', '**', 'bold') },
  { id: 'italic', label: 'Italic', key: 'Mod-i', run: state => toggleWrap(state, '_', '_', 'italic') },
  { id: 'heading', label: 'Heading', run: state => toggleLinePrefix(state, '## ') },
  { id: 'link', label: 'Link', key: 'Mod-k', run: insertLink },
  { id: 'wiki', label: 'Wiki link', key: 'Mod-Shift-k', run: state => toggleWrap(state, '[[', ']]', 'Page') },
  { id: 'code', label: 'Code', key: 'Mod-e', run: state => toggleWrap(state, '`', '`', 'code') },
  { id: 'quote', label: 'Quote', run: state => toggleLinePrefix(state, '> ') },
  { id: 'list', label: 'List', run: state => toggleLinePrefix(state, '- ') },
  { id: 'task', label: 'Task', run: state => toggleLinePrefix(state, '- [ ] ') },
]
