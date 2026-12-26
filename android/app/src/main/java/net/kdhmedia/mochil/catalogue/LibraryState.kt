package net.kdhmedia.mochil.catalogue

data class LibraryState(
    /** Every source library as the server/device listed it, including ones hidden from the rail. */
    val allLibraries: List<LibrarySummary> = emptyList(),
    /** The rail entries: connected Jellyfin views collapsed into one row per connection, then filtered for visibility. */
    val libraries: List<LibrarySummary> = emptyList(),
    /** Visibility-filtered source libraries (before connected grouping); what the connection hub lists. */
    val visibleSourceLibraries: List<LibrarySummary> = emptyList(),
    val selected: LibrarySummary? = null,
    val grouping: PublicationGrouping = PublicationGrouping.Series,
    /** How the ungrouped list of all books is ordered: "" for title, or "author", "series", "recent". */
    val sort: String = "",
    val seriesLayout: PublicationLayout = PublicationLayout.Covers,
    val booksLayout: PublicationLayout = PublicationLayout.Covers,
    val query: String = "",
    val bucket: String = "",
    /** The reading-status chip over the plain list of books; All when no chip is chosen or the view has no such list. */
    val status: BookStatusFilter = BookStatusFilter.All,
    /** Size of each status tab for the open shelf and search; a tab not in the map has no known count yet. */
    val statusCounts: Map<BookStatusFilter, Int> = emptyMap(),
    val books: List<BookSummary> = emptyList(),
    val series: List<SeriesSummary> = emptyList(),
    val authors: List<AuthorSummary> = emptyList(),
    val collections: List<PublicationCollection> = emptyList(),
    val allCollections: List<PublicationCollection> = emptyList(),
    val allCollectionsLoading: Boolean = false,
    /** True while the open collection was reached from the combined Collections place, so back returns there. */
    val collectionFromAll: Boolean = false,
    val allCollectionsError: String? = null,
    val selectedCollection: PublicationCollection? = null,
    val selectedSeries: SeriesSummary? = null,
    val selectedAuthor: AuthorSummary? = null,
    val selectedBook: BookSummary? = null,
    val expandedSeries: String? = null,
    val seriesBooks: List<BookSummary> = emptyList(),
    val initialLoading: Boolean = true,
    val loadingMore: Boolean = false,
    val groupLoading: Boolean = false,
    val groupLoadingMore: Boolean = false,
    val groupNextCursor: String? = null,
    val nextCursor: String? = null,
    val error: String? = null,
    val groupError: String? = null,
    val openingBookId: String? = null,
    val openingTitle: String = "",
    val openingDone: Long = 0,
    val openingTotal: Long = 0,
    val openError: String? = null,
    val downloadedOnly: Boolean = false,
    val downloadedBooks: List<BookSummary> = emptyList(),
    val offlineOnly: Boolean = false,
    val offlineDiagnostic: String? = null,
)

internal enum class LibraryRetryTarget { Discovery, Shelf, Group }

internal fun libraryRetryTarget(
    hasSelectedLibrary: Boolean,
    hasOpenGroup: Boolean,
): LibraryRetryTarget = when {
    hasOpenGroup -> LibraryRetryTarget.Group
    hasSelectedLibrary -> LibraryRetryTarget.Shelf
    else -> LibraryRetryTarget.Discovery
}

internal fun LibraryState.withRefreshedLibraries(
    all: List<LibrarySummary>,
    visible: List<LibrarySummary>,
): LibraryState = shelved(all, visible).copy(offlineOnly = false, offlineDiagnostic = null)

/**
 * The same shelf walk for a change this device made on its own — a video server signed in or out — which says nothing
 * about whether the server is reachable, so the offline flags stay as they are.
 */
internal fun LibraryState.withDeviceLibraries(
    all: List<LibrarySummary>,
    visible: List<LibrarySummary>,
): LibraryState = shelved(all, visible)

private fun LibraryState.shelved(
    all: List<LibrarySummary>,
    visible: List<LibrarySummary>,
): LibraryState {
    val rail = groupConnectedLibraries(visible)
    val refreshedSelection = selected?.let { old ->
        rail.firstOrNull { it.id == old.id }
            ?: visible.firstOrNull { it.id == old.id }?.jellyfinConnectionId?.let { connectionId ->
                rail.firstOrNull { it.id == connectedConnectionLibraryId(connectionId) }
            }
    } ?: rail.firstOrNull { it.isPublicationLibrary() }
        ?: rail.firstOrNull()
    val changedShelf = selected?.id != refreshedSelection?.id
    return copy(
        allLibraries = all,
        libraries = rail,
        visibleSourceLibraries = visible,
        selected = refreshedSelection,
        books = if (changedShelf) emptyList() else books,
        // A different library starts unfiltered, as if it had been chosen from the pills.
        status = if (changedShelf) BookStatusFilter.All else status,
        series = if (changedShelf) emptyList() else series,
        authors = if (changedShelf) emptyList() else authors,
    )
}

fun LibraryState.currentLayout(): PublicationLayout =
    if (grouping.usesGroupLayout()) seriesLayout else booksLayout

/** Series, Authors and Collections are all indexes of things, so they share one covers/list choice. */
fun PublicationGrouping.usesGroupLayout(): Boolean = isGrouped() || this == PublicationGrouping.Collections

fun PublicationGrouping.isGrouped(): Boolean =
    this == PublicationGrouping.Series || this == PublicationGrouping.Authors

/** The chips filter the plain list of books on the server, so they belong to that list online and nowhere else. */
fun LibraryState.showsStatusChips(keepDetailFilters: Boolean = false): Boolean =
    selected?.isPublicationLibrary() == true &&
        (grouping == PublicationGrouping.Books || grouping == PublicationGrouping.Recent) &&
        !downloadedOnly && !offlineOnly &&
        // On a wide screen the list stays on screen beside the open book, and the chips are the only sign of its filter.
        (keepDetailFilters || (selectedBook == null && selectedSeries == null && selectedAuthor == null))

internal fun LibraryState.bookSort(): String =
    when (grouping) { PublicationGrouping.Recent -> "recent"; PublicationGrouping.Books -> sort; else -> "" }

internal fun toggledPublicationBucket(current: String, selected: String): String =
    if (current == selected) "" else selected

fun LibrarySummary.isPublicationLibrary(): Boolean = kind.lowercase() in setOf(
    "books",
    "book",
    "lightnovels",
    "lightnovel",
    "comics",
    "comic",
    "manga",
    "mixed",
    "calibre",
)
