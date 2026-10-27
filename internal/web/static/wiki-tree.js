function folderNode() { return { folders: new Map(), pages: [], path: '' } }

export function wikiTree(pages, folderPaths = []) {
  const root = folderNode()
  const ensure = folder => {
    let node = root
    const walked = []
    for (const part of String(folder || '').split('/').filter(Boolean)) {
      walked.push(part)
      if (!node.folders.has(part)) node.folders.set(part, folderNode())
      node = node.folders.get(part)
      node.path = walked.join('/')
    }
    return node
  }
  for (const folder of folderPaths) ensure(folder)
  for (const page of pages) ensure(page.folder).pages.push(page)
  return root
}

function pageButton(page, escapeHTML, currentID, depth, branch = false) {
  const childPath = [page.folder, page.title].filter(Boolean).join('/')
  return `<button draggable="true" data-wiki-id="${page.id}" data-drop-folder="${escapeHTML(childPath)}" class="wiki-page ${branch ? 'wiki-page-parent ' : ''}${currentID === page.id ? 'active' : ''}" style="--tree-depth:${depth}"><strong>${escapeHTML(page.title)}</strong><small>${new Date(page.updated_at).toLocaleDateString()}</small></button>`
}

export function renderWikiTree(node, escapeHTML, currentID = '', depth = 0) {
  const folders = new Map([...node.folders.entries()].sort(([a], [b]) => a.localeCompare(b)))
  const pages = [...node.pages].sort((a, b) => a.title.localeCompare(b.title))
  const pageHTML = pages.map(page => {
    const match = [...folders.entries()].find(([name]) => name.localeCompare(page.title, undefined, { sensitivity: 'accent' }) === 0)
    if (!match) return pageButton(page, escapeHTML, currentID, depth)
    folders.delete(match[0])
    return `<details class="wiki-page-branch" open><summary>${pageButton(page, escapeHTML, currentID, depth, true)}</summary>${renderWikiTree(match[1], escapeHTML, currentID, depth + 1)}</details>`
  })
  const folderHTML = [...folders.entries()].map(([name, child]) => `<details class="wiki-folder" open><summary data-drop-folder="${escapeHTML(child.path)}" style="--tree-depth:${depth}">${escapeHTML(name)}</summary>${renderWikiTree(child, escapeHTML, currentID, depth + 1)}</details>`)
  return [...folderHTML, ...pageHTML].join('')
}
