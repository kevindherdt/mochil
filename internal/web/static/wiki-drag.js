export function bindWikiDrag(root, movePage) {
  let draggedID = ''
  root.addEventListener('dragstart', event => {
    const page = event.target.closest('[data-wiki-id]')
    if (!page) return
    draggedID = page.dataset.wikiId
    page.classList.add('dragging')
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', draggedID)
  })
  root.addEventListener('dragend', event => {
    event.target.closest('[data-wiki-id]')?.classList.remove('dragging')
    root.querySelectorAll('.drop-target').forEach(node => node.classList.remove('drop-target'))
    draggedID = ''
  })
  root.addEventListener('dragover', event => {
    const target = event.target.closest('[data-drop-folder]') || root
    if (!draggedID || target.closest('[data-wiki-id]')?.dataset.wikiId === draggedID) return
    event.preventDefault()
    root.querySelectorAll('.drop-target').forEach(node => node.classList.remove('drop-target'))
    target.classList.add('drop-target')
    event.dataTransfer.dropEffect = 'move'
  })
  root.addEventListener('drop', event => {
    if (!draggedID) return
    event.preventDefault()
    const target = event.target.closest('[data-drop-folder]')
    root.querySelectorAll('.drop-target').forEach(node => node.classList.remove('drop-target'))
    movePage(draggedID, target?.dataset.dropFolder || '')
  })
}
