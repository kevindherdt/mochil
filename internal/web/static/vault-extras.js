// Wiring for the wiki's navigation helpers: quick switcher, tag pages and
// drag-to-move. The library owns the data; this only connects the pieces.
import { mountVaultSwitcher } from './vault-switcher.js?v=2'
import { mountVaultDrag } from './vault-dnd.js?v=1'
import { openTagPage, loadTags } from './vault-tags.js?v=1'
import { newPagePath } from './vault-find.js?v=1'
import { isVaultPage } from './vault-pages.js?v=1'

export function mountVaultExtras({ document, $, escapeHTML, requestJSON, library, items, entries, writable, active, openText, reload }) {
  const inVault = () => document.body?.classList.contains('vault-reading')
  const pageById = id => items().find(entry => entry.id === id)

  function showTag(tag) {
    const pane = $('#documents .vault-pane')
    if (pane) openTagPage({ pane, tag, library: library(), libraryName: items()[0]?.library_name, items: items(), requestJSON, escapeHTML })
      .catch(error => { pane.innerHTML = `<section class="document-reader-error"><p>${escapeHTML(error.message)}</p></section>` })
  }

  const switcher = mountVaultSwitcher({
    document,
    escapeHTML,
    source: () => inVault()
      ? { pages: entries().filter(isVaultPage), writable: writable(), tags: () => loadTags(library(), requestJSON) }
      : null,
    onOpen: page => openText(pageById(page.id) || page),
    onTag: showTag,
    onCreate: async path => {
      await requestJSON(`/api/vaults/${encodeURIComponent(library())}/pages`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ path: newPagePath(path), content: '' }),
      })
      await reload()
      const created = items().find(entry => entry.path === path)
      if (created) openText(created)
    },
  })

  const root = $('#documents')
  const say = message => {
    const aside = root.querySelector('.vault-workspace aside')
    if (!aside) return
    aside.querySelector('.vault-drag-status')?.remove()
    aside.insertAdjacentHTML('afterbegin', `<p class="vault-drag-status" role="status">${escapeHTML(message)}</p>`)
    setTimeout(() => aside.querySelector('.vault-drag-status')?.remove(), 6000)
  }
  mountVaultDrag({
    root,
    canMove: () => inVault() && writable(),
    findPage: pageById,
    library,
    requestJSON,
    onMoved: async (page, destination) => {
      const wasOpen = active() === page.id
      await reload()
      const moved = items().find(entry => entry.path === destination)
      if (wasOpen && moved) openText(moved)
    },
    onError: say,
  })
  return { openSwitcher: switcher.open, showTag }
}
