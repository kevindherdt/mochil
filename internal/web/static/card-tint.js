// A card takes its colour from its own artwork instead of from a blurred copy of it. The colour is
// the average of the cover's lively pixels (the same measurement the expanded player uses), mixed a
// little into the card as a glow behind the top-left corner, so a shelf reads as a row of coloured
// objects rather than a row of identical grey boxes.
import { dominantColour } from './audio-player-tint.js?v=4'

const SIZE = 16

function colour(image) {
  try {
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = SIZE
    const context = canvas.getContext('2d', { willReadFrequently: true })
    context.drawImage(image, 0, 0, SIZE, SIZE)
    return dominantColour(context.getImageData(0, 0, SIZE, SIZE).data)
  } catch {
    // A cross-origin or not-yet-decodable image simply keeps the card's plain surface.
    return ''
  }
}

export function createCardTint({
  root = document,
  selector = '.jump-card, .book-grid .book, .series-cover-grid .series-card',
  Observer = globalThis.IntersectionObserver,
  MutationObserverClass = globalThis.MutationObserver,
} = {}) {
  const done = new WeakSet()

  function paint(card) {
    if (done.has(card)) return
    const image = card.querySelector('img')
    if (!image) return
    const apply = () => {
      const value = colour(image)
      if (!value) return
      done.add(card)
      card.style.setProperty('--art-tint', value)
    }
    if (image.complete && image.naturalWidth) apply()
    else image.addEventListener('load', apply, { once: true })
  }

  // Only cards that have been on screen are sampled: a grid of three hundred books must not cost
  // three hundred canvas reads at boot.
  const watcher = Observer ? new Observer((entries) => {
    for (const entry of entries) if (entry.isIntersecting) { paint(entry.target); watcher.unobserve(entry.target) }
  }, { rootMargin: '200px' }) : null

  function scan(node) {
    if (!node || node.nodeType !== 1) return
    const cards = node.matches?.(selector) ? [node] : [...node.querySelectorAll(selector)]
    for (const card of cards) {
      if (watcher) watcher.observe(card)
      else paint(card)
    }
  }

  scan(root)
  if (MutationObserverClass) {
    new MutationObserverClass((records) => {
      for (const record of records) for (const node of record.addedNodes) scan(node)
    }).observe(root, { childList: true, subtree: true })
  }

  return { scan }
}
