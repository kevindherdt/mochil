package net.kdhmedia.mochil.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import net.kdhmedia.mochil.jellyfin.jellyfinBrowseCatalogs
import net.kdhmedia.mochil.jellyfin.jellyfinBrowseHasTab
import net.kdhmedia.mochil.video.BrowseViewModel
import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoSection
import net.kdhmedia.mochil.video.browsePage
import net.kdhmedia.mochil.video.browseSearchTargets
import net.kdhmedia.mochil.video.browseSeriesTab
import net.kdhmedia.mochil.video.browseShelfKey

/**
 * A Jellyfin connection on the phone, from its poster rows down to one title.
 *
 * Four things can be on screen and exactly one is: the rows; a catalog's full grid ("See all", a filter catalog); a
 * series opened from a row (the grid's own show page, so seasons and episodes are the ones the grid already draws); a
 * film opened from a row. Back from each goes one step toward the rows, and none of them asks the server for anything
 * on the way back — the rows are still in [BrowseViewModel] and the connection's state is a reset, not a request.
 *
 * [grid] draws the existing video screen for whichever library the video state currently holds.
 */
@Composable
internal fun JellyfinConnectionPage(
    connectionId: String,
    kind: String,
    sections: List<VideoSection>,
    videos: VideoBindings,
    openCatalog: VideoCatalog?,
    onOpenCatalog: (VideoCatalog?) -> Unit,
    grid: @Composable () -> Unit,
) {
    val browse: BrowseViewModel = viewModel()
    LaunchedEffect(connectionId) {
        browse.useConnection(connectionId)
        // The connection's own state: it carries "has versions" and the film details a row opens into.
        videos.open(connectionId, kind)
    }

    var tabSeries by rememberSaveable(connectionId) { mutableStateOf(false) }
    var openMovie by remember(connectionId) { mutableStateOf<VideoItem?>(null) }
    var showFromRows by remember(connectionId) { mutableStateOf(false) }

    val hasMovies = jellyfinBrowseHasTab(sections, false)
    val hasSeries = jellyfinBrowseHasTab(sections, true)
    val series = browseSeriesTab(tabSeries, hasMovies, hasSeries)
    val settings by browse.settings.collectAsStateWithLifecycle()
    val loads by browse.rows.collectAsStateWithLifecycle()
    val resumeByTab by browse.resume.collectAsStateWithLifecycle()
    val search by browse.search.collectAsStateWithLifecycle()
    val tabCatalogs = jellyfinBrowseCatalogs(sections, series)
    val page = remember(tabCatalogs, settings) { browsePage(tabCatalogs, settings) }

    // Series catalogs that should be searched as series: series-only + both-tabs when current tab is series.
    val seriesIds = remember(tabCatalogs, series) {
        val moviesIds = jellyfinBrowseCatalogs(sections, false).map { it.libraryId }.toSet()
        val seriesIds = jellyfinBrowseCatalogs(sections, true).map { it.libraryId }.toSet()
        val bothTabs = moviesIds.intersect(seriesIds)
        val seriesOnly = seriesIds - moviesIds
        seriesOnly + if (series) bothTabs else emptySet()
    }

    LifecycleResumeEffect(tabCatalogs, series) {
        if (openCatalog == null) browse.loadContinue(tabCatalogs, series)
        onPauseOrDispose { }
    }

    fun backToRows() {
        showFromRows = false
        onOpenCatalog(null)
        videos.open(connectionId, kind)
    }

    val state = PosterRowsState(videos.artworkUrl, videos.authorizationHeader)
    val allCatalogs = sections.flatMap { it.catalogs }
    val actions = PosterRowsActions(
        needRow = browse::requestRow,
        releaseRow = browse::releaseRow,
        seeAll = { catalog -> onOpenCatalog(catalog); videos.open(catalog.libraryId, catalog.kind) },
        openItem = { item ->
            if (item.folder) {
                val catalog = allCatalogs.firstOrNull { it.libraryId == item.libraryId }
                if (catalog != null) {
                    onOpenCatalog(catalog)
                    videos.open(catalog.libraryId, catalog.kind)
                }
                videos.openCollection(item)
            } else {
                openMovie = item
                videos.loadMovieDetails(item)
            }
        },
        openShow = { catalog, show -> showFromRows = true; videos.openCatalogShow(catalog, show) },
        playResume = videos.play,
    )

    val movie = openMovie
    val collection = videos.state.collection
    when {
        openCatalog != null -> Column(Modifier.fillMaxSize()) {
            // One bar for two levels: inside a collection it carries the collection's name and the catalog it came
            // from, and its back arrow goes up one level, so no second header is stacked under the first and the
            // arrow and the system gesture agree.
            CatalogBackBar(
                name = collection?.name ?: openCatalog.name,
                details = collection?.let { openCatalog.name },
                backLabel = collection?.let { "Back to ${openCatalog.name}" } ?: "Back to catalogs",
            ) {
                if (collection != null) videos.closeCollection() else backToRows()
            }
            Box(Modifier.weight(1f)) { grid() }
        }
        showFromRows && videos.state.selectedShow != null -> Box(Modifier.fillMaxSize()) {
            grid()
            // Registered after the grid's own handler so it is the one that answers: it must leave the series for the
            // rows, where the grid's would leave it for that series' catalog.
            BackHandler { backToRows() }
        }
        movie != null -> {
            BackHandler { openMovie = null }
            MobileMovieDetail(
                movie, videos.state.details["item:${movie.id}"], videos.state.versionsAvailable, videos.artworkUrl, videos.authorizationHeader,
                onBack = { openMovie = null }, onPlay = videos.play, onVersions = videos.openVersions,
            )
            videos.state.versionChoice?.let { choice -> VersionChoiceDialog(choice, videos.pickVersion, videos.closeVersions) }
        }
        else -> {
            PosterRowsBrowse(
                model = PosterRowsModel(series, hasMovies, hasSeries, page, resumeByTab[browseShelfKey(tabCatalogs, series)].orEmpty(), loads, settings, search),
                state = state,
                actions = actions,
                onSeries = { tabSeries = it },
                onSearch = { query -> browse.search(query, browseSearchTargets(jellyfinBrowseCatalogs(sections, false), jellyfinBrowseCatalogs(sections, true), series), seriesIds) },
                onToggleRow = browse::toggleRow,
                onMoveRow = { catalog, by -> browse.moveRow(page.editable, catalog, by) },
                onOpenFilter = actions.seeAll,
            )
        }
    }
}
