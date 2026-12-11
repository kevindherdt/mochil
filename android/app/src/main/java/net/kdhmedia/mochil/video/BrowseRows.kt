package net.kdhmedia.mochil.video

import net.kdhmedia.mochil.jellyfin.jellyfinIsFilterCatalog

/**
 * The rules of a server's poster-row page, apart from any screen so the phone and the television draw the same page
 * from the same answers.
 *
 * The page follows the shape a catalog-driven streaming client uses: one row per catalog under a Movies/Series choice,
 * a "Continue Playing" row above them, and the catalogs that only narrow the library (`By Year`, `Language`) behind a
 * single Filters control instead of in the page body. What a row holds and how its titles page is the server's
 * business; nothing here decides it.
 */

/** How many titles one row asks for. A row is a taste of a catalog; "See all" opens the whole grid. */
internal const val BROWSE_ROW_LIMIT = 20

/** How many row requests may be out at once, so a server with thirty catalogs is not asked thirty questions together. */
internal const val BROWSE_ROWS_IN_FLIGHT = 3

/**
 * Which tab the page shows. A tab is offered only when the server has catalogs under it, so a request for Series on a
 * server with none falls back to Movies, and a server with only series opens on Series whatever was asked.
 */
internal fun browseSeriesTab(requestedSeries: Boolean, hasMovies: Boolean, hasSeries: Boolean): Boolean = when {
    requestedSeries && hasSeries -> true
    hasMovies -> false
    else -> hasSeries
}

/**
 * What a person chose to do with a server's rows: which to hide and in what order to draw the rest.
 *
 * Both are lists of catalog library ids and both tolerate ids that no longer exist, because the server's catalogs can
 * change under a saved choice. A catalog the choice has never heard of is a new one: it is drawn, after the ones that
 * were ordered, in the server's order.
 */
internal data class BrowseRowSettings(
    val hidden: Set<String> = emptySet(),
    val order: List<String> = emptyList(),
)

/** One tab's catalogs split the way the page uses them. */
internal data class BrowsePage(
    /** The rows drawn, in order: not a filter, not hidden. */
    val rows: List<VideoCatalog>,
    /** Catalogs behind the Filters control. */
    val filters: List<VideoCatalog>,
    /** Every catalog that can be a row, hidden or not, in the order the rows would take: what "Edit rows" lists. */
    val editable: List<VideoCatalog>,
)

internal fun browsePage(tabCatalogs: List<VideoCatalog>, settings: BrowseRowSettings = BrowseRowSettings()): BrowsePage {
    val (filters, candidates) = tabCatalogs.partition(::jellyfinIsFilterCatalog)
    val rank = settings.order.withIndex().associate { (index, id) -> id to index }
    // sortedBy is stable: catalogs with no saved position keep the server's order behind the ones that have one.
    val editable = candidates.sortedBy { rank[it.libraryId] ?: Int.MAX_VALUE }
    return BrowsePage(
        rows = editable.filterNot { it.libraryId in settings.hidden },
        filters = filters,
        editable = editable,
    )
}

/** [settings] with one row shown or hidden. */
internal fun BrowseRowSettings.toggled(libraryId: String): BrowseRowSettings =
    copy(hidden = if (libraryId in hidden) hidden - libraryId else hidden + libraryId)

/**
 * [settings] with the row [libraryId] moved [by] places within [editable] (negative is up). The whole order is stored
 * from then on, so a row added by the server later cannot slip between two the person placed. The other tab's rows
 * keep their relative order by rewriting only the current tab's IDs in their original positions.
 */
internal fun BrowseRowSettings.moved(editable: List<VideoCatalog>, libraryId: String, by: Int): BrowseRowSettings {
    val currentIds = editable.map { it.libraryId }.toMutableList()
    val from = currentIds.indexOf(libraryId)
    val to = (from + by).coerceIn(0, (currentIds.size - 1).coerceAtLeast(0))
    if (from < 0 || from == to) return this
    currentIds.add(to, currentIds.removeAt(from))
    // If there's no saved order yet, the reordered current tab is the whole order.
    if (order.isEmpty()) return copy(order = currentIds)
    // Rewrite only the current tab's IDs in the full order, keeping other-tab IDs in their original positions.
    val currentSet = currentIds.toSet()
    val newOrder = order.map { if (it in currentSet) currentIds.removeFirstOrNull() ?: it else it }
    // If some current-tab IDs weren't in the old order (first save or server added new), append them.
    return copy(order = newOrder + currentIds)
}

/** One thing the page draws under the tab switch. */
internal sealed interface BrowseEntry {
    val key: String

    /** What the owner is part-way through. Always the first entry, and absent when there is nothing to resume. */
    data class Continue(val items: List<VideoItem>) : BrowseEntry {
        override val key: String get() = "continue"
    }

    data class Row(val catalog: VideoCatalog) : BrowseEntry {
        override val key: String get() = "row:${catalog.libraryId}"
    }
}

/** The page top to bottom: "Continue Playing" when there is something to resume, then one entry per visible row. */
internal fun browseEntries(page: BrowsePage, resume: List<VideoItem>): List<BrowseEntry> =
    listOfNotNull(resume.takeIf { it.isNotEmpty() }?.let(BrowseEntry::Continue)) + page.rows.map(BrowseEntry::Row)

/**
 * The catalogs a search asks, in the order its groups are drawn: the open tab's rows first, then the other tab's.
 * Filter catalogs are left out because what they list is values to filter by, not titles, and hidden rows are kept
 * because hiding a row from the page is not a decision to never find its titles.
 */
internal fun browseSearchTargets(movies: List<VideoCatalog>, series: List<VideoCatalog>, seriesFirst: Boolean): List<VideoCatalog> {
    val (first, second) = if (seriesFirst) series to movies else movies to series
    return (first + second).filterNot(::jellyfinIsFilterCatalog).distinctBy { it.libraryId }
}
