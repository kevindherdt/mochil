package net.kdhmedia.mochil.video

import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import net.kdhmedia.mochil.video.source.VideoSource

/**
 * What a server's browse screen offers under "Continue Playing" for one tab: what the owner is part-way through in any
 * of the tab's catalogs, one card per film or per series.
 *
 * Jellyfin keeps the resume list per view, so each catalog is asked on its own and the answers are merged in catalog
 * order. A catalog that fails is skipped rather than failing the shelf — it is the page's first row, and an error over
 * the whole page because one view was down would hide everything below it. The tab decides the kind: Movies keeps
 * films, Series keeps episodes and collapses them to the newest per show, because two half-watched episodes of one
 * series are one thing to resume, not two.
 */
internal suspend fun videoBrowseContinue(
    catalogs: List<VideoCatalog>,
    series: Boolean,
    limit: Int = TV_SHELF_LIMIT,
    fetch: suspend (VideoCatalog) -> List<VideoItem>,
): List<VideoItem> = coroutineScope {
    catalogs.map { catalog -> async { runCatching { fetch(catalog) }.getOrDefault(emptyList()) } }
        .awaitAll()
        .flatten()
        .filter { (it.show.isNotBlank()) == series }
        .distinctBy { if (series) it.show else it.id }
        .take(limit)
}

/** One catalog's first page as a row, or null when it holds nothing this app can draw. Throws on network/server errors so the caller can distinguish failure from an empty catalog. */
internal fun VideoSource.browseRow(catalog: VideoCatalog, series: Boolean, limit: Int, query: String = ""): VideoBrowseShelf? =
    if (series) {
        val shows = browseShows(catalog.libraryId, limit, query).items
            .distinctBy { it.sourceName }
            .take(limit)
        shows.takeIf { it.isNotEmpty() }?.let { VideoBrowseShelf(catalog, shows = it) }
    } else {
        val items = browseVideos(catalog.libraryId, limit, query).items
            // One poster per series: a view sorted by date hands back six episodes of one show, which reads as one
            // title printed six times instead of six things to pick from.
            .distinctBy { it.show.ifBlank { it.id } }
            .take(limit)
        items.takeIf { it.isNotEmpty() }?.let { VideoBrowseShelf(catalog, items = it) }
    }
