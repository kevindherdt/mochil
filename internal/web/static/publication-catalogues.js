import { createAuthorCatalogue } from './author-catalogue.js?v=9'
import { createBookCatalogue } from './book-catalogue.js?v=7'
import { createContinueCatalogue } from './continue-catalogue.js?v=1'
import { createBookSortBar } from './book-sort-bar.js?v=3'
import { watchBookLists } from './book-list-table.js?v=3'
import { createReadingStrip } from './library-reading-strip.js?v=3'
import { createSeriesCatalogue } from './series-catalogue.js?v=18'

export function createPublicationCatalogues({
  $, document, escapeHTML, requestJSON, createBoundedWindow, createContinuousPager,
  cards, collections, libraryState, getBrowseMode, getSeriesLayout, getItemLayout,
  getActiveBucket, onNavigationChange, setCurrentBucket,
}) {
  let books, series, authors, continuing
  const sortBar = createBookSortBar({ $, document, reload: () => books.load(true) })
  watchBookLists(document.querySelector('#library-view') || document.body, { document, window })
  books = createBookCatalogue({
    $, requestJSON, createBoundedWindow, createContinuousPager, cards, collections, libraryState,
    getItemLayout, getSort: () => ['recent', 'discover'].includes(getBrowseMode()) ? 'recent' : sortBar.get(),
    isActive: () => ['books', 'recent', 'discover'].includes(getBrowseMode()),
    abortSeries: () => { series?.abort(); authors?.abort(); continuing?.abort() },
    onNavigationChange, setCurrentBucket,
  })
  series = createSeriesCatalogue({
    $, document, escapeHTML, requestJSON, createBoundedWindow, createContinuousPager, cards, collections, libraryState,
    getBrowseMode, getSeriesLayout, getItemLayout, getActiveBucket,
    abortBooks: () => { books.abort(); authors?.abort(); continuing?.abort() },
  })
  authors = createAuthorCatalogue({
    $, document, escapeHTML, requestJSON, createBoundedWindow, createContinuousPager, cards, collections, libraryState,
    getBrowseMode, getItemLayout, getGroupLayout: getSeriesLayout, getActiveBucket,
    abortOthers: () => { books.abort(); series.abort(); continuing?.abort() },
  })
  continuing = createContinueCatalogue({
    $, requestJSON, cards, collections, libraryState, getBrowseMode, getItemLayout,
    abortOthers: () => { books.abort(); series.abort(); authors.abort() },
  })
  books.bind()
  series.bind()
  authors.bind()
  const abortAll = () => [books, series, authors, continuing].forEach(catalogue => catalogue.abort())
  const readingStrip = createReadingStrip({ $, document, escapeHTML, requestJSON, libraryState, cards })
  return { books, series, authors, continuing, readingStrip, sortBar, abortAll }
}
