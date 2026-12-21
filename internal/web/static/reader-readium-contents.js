// Contents, Hardcover match and search wiring for the Readium reader.
import { createReaderHardcover } from './reader-hardcover.js?v=3'
import { createReaderSearch } from './reader-search.js?v=4'
import { createReadiumSearch, highlightNear } from './readium-search.js?v=2'

export function createReadiumContents({ $, document, library, id, publication, order, base, timing, step, Locator, navigator }) {
  const dialog = $('#contents')
  const list = $('#toc-list')
  const flat = (links, depth = 0) => (links || []).flatMap(link => [{ link, depth }, ...flat(link.children?.items ?? link.children, depth + 1)])
  const entries = flat(publication.manifest.toc?.items ?? publication.manifest.toc)
  for (const { link, depth } of entries) {
    const button = document.createElement('button')
    button.dataset.depth = String(Math.min(depth, 3))
    button.textContent = link.title || link.href
    button.onclick = () => { timing?.begin('contents jump'); navigator.goLink(link, false, () => dialog.close()) }
    list.append(button)
  }
  if (!entries.length) list.textContent = 'This book does not provide a table of contents.'
  // What this book is matched to on Hardcover, checked each time the contents are opened.
  const hardcover = createReaderHardcover({ document, library, id })
  hardcover.refresh()
  $('#toc').addEventListener('click', () => hardcover.refresh())
  // Search: chapters are read from the same URLs the reader shows, and the hit is marked once it is on screen.
  const titles = new Map(entries.map(({ link }) => [link.href.split('#')[0], link.title]))
  const chapterFrame = () => navigator._cframes?.[0]?.window
  const search = createReaderSearch({
    $,
    source: createReadiumSearch({
      order,
      titleFor: href => titles.get(href),
      chapterWindow: chapterFrame,
      fetchDocument: async href => {
        const response = await fetch(new URL(href, base).href, { credentials: 'same-origin' })
        if (!response.ok) throw new Error(`chapter returned ${response.status}`)
        return new DOMParser().parseFromString(await response.text(), 'text/html')
      },
    }),
    jumpTo: target => new Promise(resolve => {
      const locator = Locator.deserialize({ href: target.href, type: target.type, locations: { progression: target.ratio } })
      navigator.go(locator, false, () => {
        // The new page's frame needs a moment before its text can be marked. A position inside a
        // chapter is only close, so page on from there until the hit itself is showing.
        setTimeout(async () => {
          try {
            const frame = chapterFrame()
            const range = highlightNear(frame, target.query, target.ratio)
            for (let tries = 0; range && tries < 8 && chapterFrame() === frame; tries++) {
              const box = range.getBoundingClientRect()
              if (box.right > 0 && box.left < frame.innerWidth) break
              await step(box.left >= frame.innerWidth ? 1 : -1)
              await new Promise(done => setTimeout(done, 200))
            }
          } catch {}
          resolve()
        }, 250)
      })
    }),
  })
  search.attachDocument(chapterFrame()?.document)
  $('#toc').onclick = () => dialog.showModal()
  $('#close-toc').onclick = () => dialog.close()
  return { search }
}
