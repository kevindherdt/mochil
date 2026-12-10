package net.kdhmedia.mochil.video

import android.app.Application
import android.content.Intent
import android.widget.Toast
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.isActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import net.kdhmedia.mochil.auth.DeviceCredential
import net.kdhmedia.mochil.auth.DeviceCredentialStore
import net.kdhmedia.mochil.jellyfin.jellyfinIsConnectionLibrary
import net.kdhmedia.mochil.jellyfin.jellyfinVideoSources
import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.playback.PlaybackQualityPreferences
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import net.kdhmedia.mochil.video.source.VideoSource
import net.kdhmedia.mochil.video.source.VideoSourceRegistry

class VideoViewModel internal constructor(
    application: Application,
    private val sources: VideoSourceRegistry,
) : AndroidViewModel(application) {
    constructor(application: Application) : this(
        application,
        // Jellyfin libraries sit on the same shelf, so the registry resolves their keys too (see JellyfinVideoSources).
        VideoSourceRegistry(
            DeviceCredentialCache(application)::load,
            otherSource = jellyfinVideoSources(application)::sourceFor,
        ),
    )

    private val preferences = VideoBrowsePreferences(application)
    private val playbackQuality = PlaybackQualityPreferences(application)
    private val versionChoices = VideoVersionChoices(application)
    private var loadJob: Job? = null
    private var playbackJob: Job? = null
    private var versionJob: Job? = null
    private var pageJob: Job? = null
    private val contentRequests = VideoRequestGeneration()
    private val searchDebounce = VideoSearchDebounce(viewModelScope, contentRequests)
    private var pageGeneration = 0L
    private var detailsLibraryGeneration = 0L
    private val mutableState = MutableStateFlow(VideoState())
    val state = mutableState.asStateFlow()
    // Home's per-library rows live beside VideoState rather than in it: they are filled once per library, while
    // VideoState is rewritten on every focus move and every grid page of whichever library is open.
    private val mutableShelves = MutableStateFlow<List<VideoShelf>>(emptyList())
    val shelves = mutableShelves.asStateFlow()
    private var shelfJob: Job? = null
    private var shelfRequests: List<VideoShelfRequest> = emptyList()
    // A connection's browse rows, kept per tab so switching Movies -> Series -> Movies costs one request each and a
    // tab that has already painted never flashes empty on the way back.
    private val mutableBrowseShelves = MutableStateFlow<Map<String, List<VideoBrowseShelf>>>(emptyMap())
    val browseShelves = mutableBrowseShelves.asStateFlow()
    private var browseJob: Job? = null
    private var browseKey: String? = null
    private val layoutListener = preferences.listen { layout -> mutableState.update { it.copy(layout = layout) } }

    fun open(libraryId: String, kind: String) {
        if (mutableState.value.libraryId == libraryId && mutableState.value.libraryKind == kind) return
        detailsLibraryGeneration++
        // A Jellyfin connection is a list of catalogs, not a catalogue: its screen draws the rows from the directory,
        // so there is nothing to ask a server for and no loading state to show.
        if (jellyfinIsConnectionLibrary(libraryId)) {
            mutableState.value = VideoState(
                libraryId = libraryId,
                libraryKind = kind,
                layout = preferences.layout(kind),
                versionsAvailable = sources.sourceFor(libraryId)?.requiresPlaybackPreparation == true,
            )
            return
        }
        mutableState.value = VideoState(
            libraryId = libraryId,
            libraryKind = kind,
            layout = preferences.layout(kind),
            loading = true,
            // Only a source that resolves a title over the network lists more than one copy, so only that library gets
            // the chooser; every other one keeps the plain play button and never shows a choice with nothing in it.
            versionsAvailable = sources.sourceFor(libraryId)?.requiresPlaybackPreparation == true,
        )
        loadRoot()
    }

    fun openShow(show: VideoShow, season: Int? = show.seasons.firstOrNull()) {
        mutableState.update { it.copy(selectedShow = show, selectedSeason = season, loading = true, error = null, items = emptyList()) }
        loadItems(show, season)
    }

    fun selectSeason(season: Int) = mutableState.value.selectedShow?.let { openShow(it, season) }
    fun closeShow() { mutableState.update { it.copy(selectedShow = null, selectedSeason = null, items = emptyList()) }; loadRoot() }

    /**
     * Opens one series from a server's browse row.
     *
     * Its episodes belong to the catalog, not to the connection: a `jellyfin:{connection}:{view}` id is what the grid
     * asks a view with, so the open library switches to the catalog before the show opens. Nothing navigates back from
     * here — the screen returns to its rows by calling [open] with the connection, which is a state reset and no
     * request, so Back costs nothing.
     */
    fun openCatalogShow(catalogId: String, kind: String, show: VideoShow, season: Int? = show.seasons.firstOrNull()) {
        if (mutableState.value.libraryId != catalogId) {
            mutableState.value = VideoState(
                libraryId = catalogId,
                libraryKind = kind,
                layout = preferences.layout(kind),
                versionsAvailable = sources.sourceFor(catalogId)?.requiresPlaybackPreparation == true,
            )
        }
        openShow(show, season)
    }
    fun retry() {
        if (mutableState.value.pagingError != null) loadMore()
        else if (mutableState.value.selectedShow == null) loadRoot()
        else loadItems(mutableState.value.selectedShow, mutableState.value.selectedSeason)
    }
    fun refreshAfterPlayback() {
        val current = mutableState.value
        if (current.libraryId.isBlank()) return
        if (current.selectedShow == null) loadRoot()
        else {
            mutableState.value = current.copy(loading = true, error = null)
            loadItems(current.selectedShow, current.selectedSeason)
        }
    }

    fun setLayout(layout: VideoLayout) {
        val current = mutableState.value
        preferences.setLayout(current.libraryKind, layout)
        mutableState.value = current.copy(layout = layout)
    }

    fun setSearchOpen(open: Boolean) {
        mutableState.update { it.copy(searchOpen = open) }
        if (!open && mutableState.value.query.isNotBlank()) search("")
    }

    fun search(query: String) {
        loadJob?.cancel()
        pageJob?.cancel()
        mutableState.update { it.copy(
            query = query, loading = true, error = null,
            // A new query replaces the list rather than filtering it in place: the previous query's rows must not sit
            // under the new one while it loads (the screen keeps content visible during a background refresh, so the
            // emptiness here is what makes a searched list still show its spinner and its error).
            shows = emptyList(), items = emptyList(),
            showLoadingMore = false, showNextOffset = null, showPagingError = null,
            itemLoadingMore = false, itemNextOffset = null, itemPagingError = null,
        ) }
        searchDebounce.submit {
            if (mutableState.value.selectedShow == null) loadRoot() else loadItems(mutableState.value.selectedShow, mutableState.value.selectedSeason)
        }
    }

    /**
     * Opens [item], asking its source about the title first when the source needs it.
     *
     * A source that answers from the item alone — the Mochil server — is queued and started on this call, as it always
     * was. A source whose versions live behind a question (Jellyfin's `PlaybackInfo`) is asked off the main thread,
     * because that is a network round trip, and a title it cannot play is reported in the source's own words instead of
     * opening a player that can only fail.
     */
    fun play(item: VideoItem, version: String? = null) {
        val source = videoSource(item.libraryId) ?: return
        val quality = playbackQuality.effective()
        val items = mutableState.value.items
        if (!source.requiresPlaybackPreparation) {
            startPlayer(item, videoPlaybackQueue(items, item, source, quality))
            return
        }
        // One play at a time: a second press while the server is answering would start a second player on top.
        if (playbackJob?.isActive == true) return
        playbackJob = viewModelScope.launch {
            val queue = try {
                withContext(Dispatchers.IO) { preparedQueue(items, item, source, quality, version) }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (unplayable: Throwable) {
                // The sentence the server gave ("no compatible stream"), not the player's generic failure: there is no
                // player to show it, and nothing about this title would change if there were.
                Toast.makeText(getApplication(), unplayable.message.orEmpty(), Toast.LENGTH_LONG).show()
                return@launch
            }
            startPlayer(item, queue)
        }
    }

    /**
     * The queue for one title, asking for the version the person chose — or, when none was named, the one they chose last
     * time while the server still lists it.
     *
     * A remembered version that has since disappeared (the title was re-resolved and its sources changed) is dropped and
     * the title plays the way the server ranks it now, rather than failing on a choice that no longer exists.
     */
    private fun preparedQueue(
        items: List<VideoItem>,
        item: VideoItem,
        source: VideoSource,
        quality: PlaybackQuality,
        version: String?,
    ): VideoPlaybackQueue {
        val remembered = version ?: versionChoices.remembered(item.libraryId, item.id)
        if (remembered == null) return videoPlaybackQueue(items, item, source, quality)
        return try {
            videoPlaybackQueue(items, item, source, quality, remembered)
        } catch (unplayable: Throwable) {
            if (unplayable is CancellationException || version != null) throw unplayable
            versionChoices.forget(item.libraryId, item.id)
            videoPlaybackQueue(items, item, source, quality)
        }
    }

    /**
     * Opens the version chooser for [item], asking the server for its list now — this is the only fetch the chooser makes
     * and it happens when the list is opened, so a details page costs nothing to browse.
     *
     * A source without versions (the Mochil server, or anything already prepared from the item alone) opens nothing:
     * there is no list to show and its play action has no second behaviour.
     */
    fun openVersions(item: VideoItem) {
        val source = videoSource(item.libraryId) ?: return
        if (!source.requiresPlaybackPreparation) return
        versionJob?.cancel()
        mutableState.update { it.copy(versionChoice = VideoVersionChoice(item = item, loading = true)) }
        versionJob = viewModelScope.launch {
            val quality = playbackQuality.effective()
            val choice = withContext(Dispatchers.IO) {
                runCatching { source.preparePlayback(item, quality, null) }.fold(
                    onSuccess = { prepared ->
                        VideoVersionChoice(
                            item = item,
                            versions = prepared.versions,
                            selected = versionChoices.prune(item.libraryId, item.id, prepared.versions).orEmpty(),
                        )
                    },
                    onFailure = { failure ->
                        // Nothing playable is still one row: the server's own sentence, unplayable, so the chooser
                        // explains itself instead of opening empty.
                        val message = failure.message.orEmpty().ifBlank { "No versions were listed for this title." }
                        VideoVersionChoice(
                            item = item,
                            versions = listOf(VideoPlaybackVersion(id = "", label = message, notice = message)),
                        )
                    },
                )
            }
            // A chooser closed while the server was answering must not reopen itself when the answer lands.
            mutableState.update { state ->
                if (state.versionChoice?.item?.id == item.id) state.copy(versionChoice = choice) else state
            }
        }
    }

    /** Plays the row the chooser was showing, and remembers it for the next time this title is opened. */
    fun playVersion(version: VideoPlaybackVersion) {
        val choice = mutableState.value.versionChoice ?: return
        if (!version.playable) return
        versionChoices.remember(choice.item.libraryId, choice.item.id, version.id)
        closeVersions()
        play(choice.item, version.id)
    }

    fun closeVersions() {
        versionJob?.cancel()
        mutableState.update { it.copy(versionChoice = null) }
    }

    /** Starts the player for the entry a queue says is current; a queue with nothing playable opens no player. */
    private fun startPlayer(item: VideoItem, queue: VideoPlaybackQueue) {
        val entry = queue.entries.getOrNull(queue.currentIndex) ?: return
        val intent = Intent(getApplication(), VideoPlayerActivity::class.java).apply {
            putExtra(VideoPlayerActivity.EXTRA_LIBRARY_ID, item.libraryId)
            putExtra(VideoPlayerActivity.EXTRA_ITEM_ID, item.id)
            putExtra(VideoPlayerActivity.EXTRA_TITLE, item.displayTitle)
            putExtra(VideoPlayerActivity.EXTRA_URL, entry.url)
            if (entry.fallbackUrl.isNotBlank()) putExtra(VideoPlayerActivity.EXTRA_FALLBACK_URL, entry.fallbackUrl)
            putExtra(VideoPlayerActivity.EXTRA_POSITION_MS, (item.resumeSeconds * 1_000).toLong())
            putExtra(VideoPlayerActivity.EXTRA_REVISION, item.revision)
            putExtra(VideoPlayerActivity.EXTRA_PROGRESS_REVISION, item.progressRevision)
            putExtra(VideoPlayerActivity.EXTRA_FINISHED, item.finished)
            putExtra(VideoPlayerActivity.EXTRA_DURATION_SECONDS, item.durationSeconds)
            putExtra(VideoPlayerActivity.EXTRA_SUBTITLES, item.encodedVideoSubtitles())
            putExtra(VideoPlayerActivity.EXTRA_QUEUE, encodeVideoPlaybackQueue(queue))
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        getApplication<Application>().startActivity(intent)
    }

    /**
     * Fills Home's per-library rows: each video library's newest [limit] titles, in rail order, off the main thread.
     *
     * Called from a `LaunchedEffect` keyed on the request list, so the catalogue is asked once per distinct set of
     * libraries -- not on every focus move, which is what recomposes Home. A library that fails or comes back empty
     * is dropped rather than leaving a heading over nothing, and the previous rows stay on screen until the new ones
     * land so Home never flashes empty between refreshes.
     */
    fun loadShelves(requests: List<VideoShelfRequest>, limit: Int = TV_SHELF_LIMIT) {
        if (requests == shelfRequests) return
        shelfRequests = requests
        shelfJob?.cancel()
        shelfJob = viewModelScope.launch {
            val loaded = withContext(Dispatchers.IO) {
                requests.mapNotNull { request ->
                    val source = sources.sourceFor(request.libraryId) ?: return@mapNotNull null
                    runCatching { source.videos(request.libraryId, offset = 0).items }
                        .getOrNull()
                        // One card per series. A library sorted by date hands back six episodes of the same show,
                        // which on a TV row reads as one title printed six times instead of six shows to pick from.
                        ?.distinctBy { it.show.ifBlank { it.id } }
                        ?.take(limit)
                        ?.takeIf { items -> items.isNotEmpty() }
                        ?.let { items -> VideoShelf(request.libraryId, request.title, items) }
                }
            }
            mutableShelves.value = loaded
        }
    }

    /**
     * Fills a server's browse screen: one row per catalog of the chosen tab, each catalog asked once, on its own.
     *
     * Called from a `LaunchedEffect` keyed on the tab's catalogs, so the rows are asked for once per tab and a tab that
     * already painted is answered from memory instead of fetching the same nine views again. Every row is a separate
     * request — the page paints as they land rather than after the slowest — and a row that fails or comes back empty
     * is dropped, so one dead view cannot put a heading over nothing or an error over the rows that worked.
     */
    fun loadBrowseShelves(catalogs: List<VideoCatalog>, series: Boolean, limit: Int = TV_SHELF_LIMIT) {
        if (catalogs.isEmpty()) return
        val key = browseShelfKey(catalogs, series)
        if (mutableBrowseShelves.value.containsKey(key)) return
        if (browseKey == key && browseJob?.isActive == true) return
        browseKey = key
        browseJob?.cancel()
        browseJob = viewModelScope.launch {
            videoBrowseShelves(catalogs) { catalog ->
                withContext(Dispatchers.IO) { browseRow(catalog, series, limit) }
            }.collect { rows -> mutableBrowseShelves.update { it + (key to rows) } }
        }
    }

    /** One catalog's first page as a row, or null when it holds nothing this app can draw. */
    private suspend fun browseRow(catalog: VideoCatalog, series: Boolean, limit: Int): VideoBrowseShelf? {
        val source = sources.sourceFor(catalog.libraryId) ?: return null
        return if (series) {
            val shows = runCatching { source.shows(catalog.libraryId, offset = 0).items }
                .getOrNull()?.distinctBy { it.sourceName }?.take(limit)
            shows?.takeIf { it.isNotEmpty() }?.let { VideoBrowseShelf(catalog, shows = it) }
        } else {
            val items = runCatching { source.videos(catalog.libraryId, offset = 0).items }
                .getOrNull()
                // One poster per series: a view sorted by date hands back six episodes of one show, which reads as one
                // title printed six times instead of six things to pick from.
                ?.distinctBy { it.show.ifBlank { it.id } }
                ?.take(limit)
            items?.takeIf { it.isNotEmpty() }?.let { VideoBrowseShelf(catalog, items = it) }
        }
    }

    fun dismissContinueWatching(item: VideoItem) {
        val source = videoSource(item.libraryId) ?: return
        val generation = contentRequests.snapshot()
        viewModelScope.launch {
            runCatching { withContext(Dispatchers.IO) { source.dismissContinueWatching(item) } }
                .onSuccess { mutableState.update { it.copy(continueWatching = it.continueWatching.filterNot { it.libraryId == item.libraryId && it.id == item.id }) } }
                .onFailure { failure ->
                    contentRequests.onCurrentFailure(generation, failure) {
                        mutableState.update { it.copy(error = "Could not remove this video from Continue watching.") }
                    }
                }
        }
    }

    fun setWatched(item: VideoItem, watched: Boolean) {
        val source = videoSource(item.libraryId) ?: return
        val generation = contentRequests.snapshot()
        viewModelScope.launch {
            runCatching { withContext(Dispatchers.IO) { source.setWatched(item, watched) } }
                .onSuccess {
                    mutableState.value = mutableState.value.withConfirmedWatched(item, watched)
                }
                .onFailure { failure ->
                    contentRequests.onCurrentFailure(generation, failure) {
                        mutableState.update { it.copy(error = "Could not mark this episode as ${if (watched) "watched" else "unwatched"}.") }
                    }
                }
        }
    }

    /** Asks the server for a show's or movie's TMDB facts once; the page shows them when they arrive and nothing changes if there are none. */
    fun loadDetails(show: VideoShow?, item: VideoItem?) {
        val libraryId = mutableState.value.libraryId
        val source = videoSource(libraryId) ?: return
        val key = if (show != null) "show:${show.sourceName}" else "item:${item?.id.orEmpty()}"
        if (libraryId.isBlank() || key in mutableState.value.details || (show == null && item == null)) return
        val generation = detailsLibraryGeneration
        viewModelScope.launch {
            runCatching { withContext(Dispatchers.IO) { source.details(libraryId, show?.sourceName, item?.id) } }.onSuccess { found ->
                if (generation == detailsLibraryGeneration) mutableState.update { it.copy(details = it.details + (key to found)) }
            }
        }
    }

    fun artworkUrl(path: String): String = videoSource()?.artworkUrl(path).orEmpty()
    fun authorizationHeader(): String? = videoSource()?.artworkAuthorization

    fun loadMore() {
        val current = mutableState.value
        if (current.selectedShow == null && current.libraryKind in setOf("tv", "anime")) loadMoreShows() else loadMoreItems()
    }

    fun loadMoreShows() = loadMorePage(shows = true)
    fun loadMoreItems() = loadMorePage(shows = false)

    private fun loadMorePage(shows: Boolean) {
        val current = mutableState.value
        val source = videoSource(current.libraryId) ?: return
        if (shows != (current.selectedShow == null && current.libraryKind in setOf("tv", "anime"))) return
        val offset = (if (shows) current.showNextOffset else current.itemNextOffset) ?: return
        if (current.loading || if (shows) current.showLoadingMore else current.itemLoadingMore) return
        val generation = pageGeneration
        val libraryId = current.libraryId
        val query = current.query
        val show = current.selectedShow
        val season = current.selectedSeason
        mutableState.value = if (shows) current.copy(showLoadingMore = true, showPagingError = null)
            else current.copy(itemLoadingMore = true, itemPagingError = null)
        pageJob = viewModelScope.launch {
            runCatching { withContext(Dispatchers.IO) {
                if (shows) VideoNextPage(shows = source.shows(libraryId, query, offset))
                else VideoNextPage(items = source.videos(libraryId, show, season, query, offset))
            } }.onSuccess { page ->
                val latest = mutableState.value
                val latestOffset = if (shows) latest.showNextOffset else latest.itemNextOffset
                if (contentRequests.isCurrent(generation) && latestOffset == offset) {
                    mutableState.value = if (shows) latest.copy(
                        shows = latest.shows + page.shows.items,
                        showNextOffset = page.shows.nextOffset,
                        showLoadingMore = false,
                        showPagingError = null,
                    ) else latest.copy(
                        items = latest.items + page.items.items,
                        itemNextOffset = page.items.nextOffset,
                        itemLoadingMore = false,
                        itemPagingError = null,
                    )
                }
            }.onFailure { failure ->
                if (failure !is CancellationException && contentRequests.isCurrent(generation)) {
                    val latest = mutableState.value
                    val message = failure.message ?: "Could not load more videos."
                    mutableState.value = if (shows) latest.copy(showLoadingMore = false, showPagingError = message)
                        else latest.copy(itemLoadingMore = false, itemPagingError = message)
                }
            }
        }
    }

    private fun loadRoot() {
        val current = mutableState.value
        val source = videoSource(current.libraryId) ?: return fail("This device is no longer connected.")
        val generation = contentRequests.advance().also { pageGeneration = it }
        pageJob?.cancel()
        mutableState.value = current.copy(loading = true, showLoadingMore = false, showNextOffset = null, showPagingError = null, itemLoadingMore = false, itemNextOffset = null, itemPagingError = null, error = null)
        loadJob?.cancel()
        loadJob = viewModelScope.launch {
            runCatching { withContext(Dispatchers.IO) {
                val root = if (current.libraryKind in setOf("tv", "anime")) VideoNextPage(shows = source.shows(current.libraryId, current.query))
                else VideoNextPage(items = source.videos(current.libraryId, query = current.query))
                currentCoroutineContext().ensureActive()
                val watching = if (current.query.isBlank()) runCatching { source.continueWatching(current.libraryId) }.getOrDefault(emptyList()) else emptyList()
                root.copy(watching = watching)
            } }.onSuccess { root ->
                if (contentRequests.isCurrent(generation)) mutableState.update { it.copy(
                    shows = root.shows.items,
                    items = root.items.items,
                    continueWatching = root.watching,
                    showNextOffset = root.shows.nextOffset,
                    itemNextOffset = root.items.nextOffset,
                    loading = false,
                ) }
            }.onFailure { failure ->
                if (failure !is CancellationException && contentRequests.isCurrent(generation)) fail(failure.message ?: "Could not load this video library.")
            }
        }
    }

    private fun loadItems(show: VideoShow?, season: Int?) {
        val libraryId = mutableState.value.libraryId
        val source = videoSource(libraryId) ?: return fail("This device is no longer connected.")
        val query = mutableState.value.query
        val generation = contentRequests.advance().also { pageGeneration = it }
        pageJob?.cancel()
        mutableState.update { it.copy(itemLoadingMore = false, itemNextOffset = null, itemPagingError = null) }
        loadJob?.cancel()
        loadJob = viewModelScope.launch {
            runCatching { withContext(Dispatchers.IO) { source.videos(libraryId, show, season, query) } }
                .onSuccess { page -> if (contentRequests.isCurrent(generation)) mutableState.update { it.copy(items = page.items, itemNextOffset = page.nextOffset, loading = false) } }
                .onFailure { failure ->
                    if (failure !is CancellationException && contentRequests.isCurrent(generation)) fail(failure.message ?: "Could not load these videos.")
                }
        }
    }

    private fun fail(message: String) { mutableState.update { it.copy(loading = false, error = message) } }

    private fun videoSource(libraryId: String = mutableState.value.libraryId): VideoSource? = sources.sourceFor(libraryId)
}

/**
 * The device credential, read once. Every source lookup asks for it, and reading encrypted storage per request would
 * cost a key unwrap on each page.
 */
internal class DeviceCredentialCache(application: Application) {
    private val store = DeviceCredentialStore(application.applicationContext)
    private var value: DeviceCredential? = null
    private var loaded = false

    @Synchronized
    fun load(): DeviceCredential? {
        if (!loaded) {
            value = store.load()
            loaded = true
        }
        return value
    }
}

private data class VideoNextPage(
    val shows: VideoPage<VideoShow> = VideoPage(emptyList(), null),
    val items: VideoPage<VideoItem> = VideoPage(emptyList(), null),
    val watching: List<VideoItem> = emptyList(),
)

internal fun VideoItem.withWatched(watched: Boolean) = copy(
    resumeSeconds = if (watched) durationSeconds else 0.0,
    finished = watched,
    dismissed = false,
)

internal fun videoWatchedDelta(previous: Boolean, watched: Boolean): Int = when {
    watched && !previous -> 1
    !watched && previous -> -1
    else -> 0
}
