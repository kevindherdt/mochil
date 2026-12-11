package net.kdhmedia.mochil.video

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import net.kdhmedia.mochil.jellyfin.jellyfinVideoSources
import net.kdhmedia.mochil.video.source.VideoSource
import net.kdhmedia.mochil.video.source.VideoSourceRegistry

/** What the search box on a browse page has found: one group per catalog that had a match, in catalog order. */
internal data class BrowseSearchState(
    val query: String = "",
    val groups: List<VideoBrowseShelf> = emptyList(),
    val searching: Boolean = false,
)

/**
 * The state behind a Jellyfin server's poster-row page, shared by the phone and the television.
 *
 * It is a ViewModel of its own rather than more of [VideoViewModel] because that one is the grid's state and is
 * rewritten on every page of whichever catalog is open, while this is the page above the grids: rows fetched as they
 * come into view, what is part-way through, the choice of which rows to show, and a search across the catalogs. Keeping
 * them apart also means opening a catalog's grid does not discard the rows behind it.
 */
internal class BrowseViewModel internal constructor(
    application: Application,
    private val registry: VideoSourceRegistry,
) : AndroidViewModel(application) {
    constructor(application: Application) : this(
        application,
        VideoSourceRegistry(
            DeviceCredentialCache(application)::load,
            otherSource = jellyfinVideoSources(application)::sourceFor,
        ),
    )

    private fun sources(libraryId: String): VideoSource? = registry.sourceFor(libraryId)

    private val preferences = BrowseRowPreferences(application)

    private val loader = BrowseRowLoader(viewModelScope) { catalog, series ->
        withContext(Dispatchers.IO) { sources(catalog.libraryId)?.browseRow(catalog, series, BROWSE_ROW_LIMIT) }
    }

    /** Every row asked for so far, by [browseRowKey]. */
    val rows: StateFlow<Map<String, BrowseRowLoad>> = loader.rows

    fun requestRow(catalog: VideoCatalog, series: Boolean) = loader.request(catalog, series)

    fun releaseRow(catalog: VideoCatalog, series: Boolean) = loader.release(catalog, series)

    // "Continue Playing", per tab. Unlike a row it is asked again each time the page returns to the front, because
    // playing a title moves it, and the previous cards stay up until the new ones land so a refresh never flashes.
    private val mutableContinue = MutableStateFlow<Map<String, List<VideoItem>>>(emptyMap())
    val resume: StateFlow<Map<String, List<VideoItem>>> = mutableContinue.asStateFlow()
    private var continueJob: Job? = null

    fun loadContinue(catalogs: List<VideoCatalog>, series: Boolean) {
        if (catalogs.isEmpty()) return
        continueJob?.cancel()
        continueJob = viewModelScope.launch {
            val items = withContext(Dispatchers.IO) {
                videoBrowseContinue(catalogs, series) { sources(it.libraryId)?.continueWatching(it.libraryId).orEmpty() }
            }
            mutableContinue.update { it + (browseShelfKey(catalogs, series) to items) }
        }
    }

    // The connection's own choice of rows. One connection is open at a time, so one value.
    private val mutableSettings = MutableStateFlow(BrowseRowSettings())
    val settings: StateFlow<BrowseRowSettings> = mutableSettings.asStateFlow()
    private var connection = ""

    fun useConnection(connectionId: String) {
        if (connectionId == connection) return
        connection = connectionId
        mutableSettings.value = preferences.read(connectionId)
        mutableSearch.value = BrowseSearchState()
        searchJob?.cancel()
    }

    fun toggleRow(catalog: VideoCatalog) = change { it.toggled(catalog.libraryId) }

    fun moveRow(editable: List<VideoCatalog>, catalog: VideoCatalog, by: Int) = change { it.moved(editable, catalog.libraryId, by) }

    private fun change(edit: (BrowseRowSettings) -> BrowseRowSettings) {
        val next = edit(mutableSettings.value)
        if (next == mutableSettings.value || connection.isBlank()) return
        mutableSettings.value = next
        preferences.write(connection, next)
    }

    private val mutableSearch = MutableStateFlow(BrowseSearchState())
    val search: StateFlow<BrowseSearchState> = mutableSearch.asStateFlow()
    private var searchJob: Job? = null

    /**
     * Asks every catalog in [targets] for titles matching [query] and groups what comes back by catalog.
     *
     * The query is debounced and anything shorter than two characters clears the search. Catalogs are asked a few at
     * a time and a group appears as soon as its catalog answers, so the first matches are on screen while the
     * remaining catalogs are still out. A catalog that fails or has no match has no group.
     */
    fun search(query: String, targets: List<VideoCatalog>, seriesIds: Set<String>) {
        searchJob?.cancel()
        val trimmed = query.trim()
        if (trimmed.length < SEARCH_MIN_CHARS) {
            mutableSearch.value = BrowseSearchState(query = query)
            return
        }
        mutableSearch.value = BrowseSearchState(query = query, searching = true)
        searchJob = viewModelScope.launch {
            delay(SEARCH_DEBOUNCE_MS)
            videoBrowseShelves(targets) { catalog ->
                withContext(Dispatchers.IO) {
                    sources(catalog.libraryId)?.browseRow(catalog, catalog.libraryId in seriesIds, BROWSE_ROW_LIMIT, trimmed)
                }
            }.collect { groups -> mutableSearch.update { it.copy(groups = groups) } }
            mutableSearch.update { it.copy(searching = false) }
        }
    }

    private companion object {
        const val SEARCH_MIN_CHARS = 2
        const val SEARCH_DEBOUNCE_MS = 300L
    }
}
