// The wiki's note editor: Markdown stays the file, but it reads like the page
// while you write. Saves on its own a moment after you stop typing. Loaded only
// when someone edits; if it cannot load, the plain-text editor takes over.
import {
  EditorState, EditorView, Decoration, ViewPlugin, keymap, history, historyKeymap, defaultKeymap,
  indentWithTab, markdown, markdownLanguage, syntaxTree, autocompletion,
} from '/assets/vendor/codemirror/codemirror.js'
import { previewSpecs } from './vault-live-preview.js?v=3'
import { formatTools } from './vault-live-commands.js?v=1'
import { wikiLinkSource } from './vault-link-complete.js?v=1'
import { vaultMutationCommitted } from './vault-mutation-error.js?v=1'

const AUTOSAVE_MS = 1100
const RETRY_MS = 4000
const margin = 2000

function decorations(view) {
  const { state } = view
  const first = view.visibleRanges[0], last = view.visibleRanges.at(-1)
  if (!first) return Decoration.none
  const visible = { from: Math.max(0, first.from - margin), to: Math.min(state.doc.length, last.to + margin) }
  const ranges = state.selection.ranges.map(range => ({ from: range.from, to: range.to }))
  const built = []
  for (const spec of previewSpecs({ tree: syntaxTree(state), doc: state.doc, ranges, visible })) {
    if (spec.kind === 'hide') {
      // Hidden text never spans a line break.
      if (!state.doc.sliceString(spec.from, spec.to).includes('\n')) built.push(Decoration.replace({}).range(spec.from, spec.to))
    } else if (spec.kind === 'mark') built.push(Decoration.mark({ class: spec.className }).range(spec.from, spec.to))
    else built.push(Decoration.line({ class: spec.className }).range(spec.from))
  }
  return Decoration.set(built, true)
}

const livePreview = ViewPlugin.fromClass(class {
  constructor(view) { this.decorations = decorations(view) }
  update(update) {
    if (update.docChanged || update.selectionSet || update.viewportChanged || update.focusChanged) this.decorations = decorations(update.view)
  }
}, { decorations: plugin => plugin.decorations })

export function mountLiveEditor({ pane, item, content, revision, libraryName, escapeHTML, requestJSON, onClose, pages = [] }) {
  const folders = String(item.path || '').split('/').filter(Boolean).slice(0, -1)
  const crumbs = [libraryName || 'Vault', ...folders].map(part => `<span>${escapeHTML(part)}</span>`).join('<i aria-hidden="true">/</i>')
  pane.classList.add('vault-live-pane')
  pane.innerHTML = `<header class="vault-notebar"><nav class="vault-crumbs" aria-label="Location">${crumbs}</nav><div class="vault-page-actions"><span class="vault-edit-state" role="status" aria-live="polite">Saved</span><button type="button" data-vault-done class="vault-done">Done</button></div></header>
    <h1 class="vault-title">${escapeHTML(item.title)}</h1>
    <div class="vault-format" role="toolbar" aria-label="Formatting">${formatTools.map(tool => `<button type="button" data-format="${tool.id}" title="${tool.label}${tool.key ? ` (${tool.key.replace('Mod', 'Ctrl')})` : ''}">${tool.label}</button>`).join('')}</div>
    <div class="vault-live-host"></div>`
  const host = pane.querySelector('.vault-live-host')
  const state = pane.querySelector('.vault-edit-state')
  const done = pane.querySelector('[data-vault-done]')

  let current = revision
  let dirty = false
  let saving = null
  let halted = false
  let timer = 0
  let closed = false
  const url = `/api/vaults/${encodeURIComponent(item.library_id)}/pages/${encodeURIComponent(item.id)}`
  const say = (text, kind = '') => { state.textContent = text; state.dataset.kind = kind }

  async function save() {
    clearTimeout(timer)
    if (saving) return saving
    if (!dirty || halted || closed) return
    saving = (async () => {
      while (dirty && !halted && !closed) {
        const text = view.state.doc.toString()
        dirty = false
        say('Saving…')
        try {
          const result = await requestJSON(url, {
            method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ revision: current, content: text }),
          })
          if (!result.data?.revision) { halted = true; say('Saved. Close and reopen the page to keep editing.', 'warn'); break }
          current = result.data.revision
          if (!dirty) say('Saved')
        } catch (error) {
          dirty = true
          if (error.status === 409) {
            halted = true
            say('This page changed somewhere else.', 'error')
            showConflict(text)
          } else if (vaultMutationCommitted(error)) {
            halted = true; dirty = false
            say('Saved. Refresh the library before editing again.', 'warn')
          } else {
            say('Not saved. Retrying…', 'error')
            timer = setTimeout(save, RETRY_MS)
          }
          break
        }
      }
    })().finally(() => { saving = null })
    return saving
  }
  const queue = () => { dirty = true; say('Editing…'); clearTimeout(timer); timer = setTimeout(save, AUTOSAVE_MS) }

  function showConflict(mine) {
    done.textContent = 'Reload page'
    const copy = document.createElement('button')
    copy.type = 'button'
    copy.textContent = 'Copy my text'
    copy.onclick = async () => { try { await navigator.clipboard.writeText(mine); copy.textContent = 'Copied' } catch { copy.textContent = 'Select the text and copy it' } }
    state.after(copy)
    view.contentDOM.contentEditable = 'false'
  }

  const keys = formatTools.filter(tool => tool.key).map(tool => ({
    key: tool.key, preventDefault: true,
    run: target => { target.dispatch(target.state.update(tool.run(target.state), { scrollIntoView: true, userEvent: 'input' })); return true },
  }))
  const view = new EditorView({
    parent: host,
    state: EditorState.create({
      doc: content,
      extensions: [
        history(), markdown({ base: markdownLanguage }), livePreview,
        autocompletion({ override: [wikiLinkSource(() => pages)], icons: false }), EditorView.lineWrapping,
        keymap.of([...keys, { key: 'Mod-s', preventDefault: true, run: () => { save(); return true } }, indentWithTab, ...historyKeymap, ...defaultKeymap]),
        EditorView.contentAttributes.of({ 'aria-label': `Edit ${item.title}`, spellcheck: 'true', autocapitalize: 'sentences' }),
        EditorView.updateListener.of(update => { if (update.docChanged && !halted) queue() }),
        EditorView.domEventHandlers({ blur: () => { if (dirty) save() } }),
      ],
    }),
  })
  view.focus()

  pane.querySelector('.vault-format').addEventListener('pointerdown', event => event.preventDefault())
  pane.querySelector('.vault-format').addEventListener('click', event => {
    const tool = formatTools.find(candidate => candidate.id === event.target.closest('[data-format]')?.dataset.format)
    if (!tool || halted) return
    view.dispatch(view.state.update(tool.run(view.state), { scrollIntoView: true, userEvent: 'input' }))
    view.focus()
  })

  const leaving = event => { if (dirty || saving) { event.preventDefault(); event.returnValue = '' } }
  const hidden = () => { if (document.visibilityState === 'hidden') save() }
  window.addEventListener('beforeunload', leaving)
  document.addEventListener('visibilitychange', hidden)
  const teardown = () => {
    closed = true
    clearTimeout(timer)
    window.removeEventListener('beforeunload', leaving)
    document.removeEventListener('visibilitychange', hidden)
    view.destroy()
    pane.classList.remove('vault-live-pane')
  }
  done.onclick = async () => {
    done.disabled = true
    if (!halted) { await save(); if (dirty) { done.disabled = false; return } }
    teardown()
    await onClose()
  }
  return { destroy: teardown, flush: save }
}
