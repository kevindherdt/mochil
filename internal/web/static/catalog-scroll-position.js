/** Return the bucket owned by the first catalogue item intersecting the content edge. */
export function visibleCatalogueBucket(items, top) {
  for (const item of items) {
    if (item.getBoundingClientRect().bottom > top + 8) return item.dataset.bucket || '#'
  }
  return ''
}
