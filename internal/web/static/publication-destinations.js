import { createDestinationRail } from './destination-rail.js?v=2'

const destinations = [
  ['series', 'Series'],
  ['authors', 'Authors'],
  ['books', 'All'],
  ['collections', 'Collections'],
]

export function createPublicationDestinations({ element, gestureSurface, getBrowseMode, getCollectionMode, onSelect }) {
  let selected = getCollectionMode() ? 'collections' : getBrowseMode()
  const rail = createDestinationRail({
    element,
    destinations,
    attribute: 'data-publication-destination',
    getValue: () => selected,
    setValue: value => { selected = value },
    gestureSurface,
    onChange: async () => onSelect(selected),
  })
  return {
    sync() {
      selected = getCollectionMode() ? 'collections' : getBrowseMode()
      rail.sync()
    },
    setVisible: rail.setVisible,
  }
}
