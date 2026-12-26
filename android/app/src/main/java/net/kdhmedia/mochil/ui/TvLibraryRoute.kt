package net.kdhmedia.mochil.ui

import androidx.activity.compose.BackHandler
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import net.kdhmedia.mochil.audio.MusicQueueViewModel
import net.kdhmedia.mochil.jellyfin.JELLYFIN_CONNECTION_KIND
import net.kdhmedia.mochil.jellyfin.jellyfinBrowseCatalogs
import net.kdhmedia.mochil.jellyfin.jellyfinBrowseHasTab
import androidx.lifecycle.viewmodel.compose.viewModel
import net.kdhmedia.mochil.video.BrowseViewModel
import net.kdhmedia.mochil.video.browsePage
import net.kdhmedia.mochil.video.browseSearchTargets
import net.kdhmedia.mochil.jellyfin.jellyfinIsConnectionLibrary
import net.kdhmedia.mochil.video.browseSeriesTab
import net.kdhmedia.mochil.video.browseShelfKey
import net.kdhmedia.mochil.audio.canPersistMusicPlaybackQueue
import net.kdhmedia.mochil.audio.MusicState
import net.kdhmedia.mochil.audio.MusicViewModel
import net.kdhmedia.mochil.catalogue.LibrarySummary
import net.kdhmedia.mochil.catalogue.LibraryViewModel
import net.kdhmedia.mochil.catalogue.connectedConnectionIdOf
import net.kdhmedia.mochil.catalogue.connectedHubLibraries
import net.kdhmedia.mochil.catalogue.connectionHubSections
import net.kdhmedia.mochil.playback.PlaybackViewModel
import net.kdhmedia.mochil.podcast.PodcastState
import net.kdhmedia.mochil.podcast.PodcastViewModel
import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoState
import net.kdhmedia.mochil.video.VideoViewModel

/** Adapts each TV media kind to one shared, focus-aware library surface. */
@Composable
internal fun TvLibraryRoute(
    libraryViewModel: LibraryViewModel,
    musicViewModel: MusicViewModel,
    musicQueueViewModel: MusicQueueViewModel,
    playbackViewModel: PlaybackViewModel,
    podcastViewModel: PodcastViewModel,
    videoViewModel: VideoViewModel,
    gridPositions: TvGridPositionStore,
    onSelectLibrary: (LibrarySummary) -> Unit,
    onPlayVideo: (VideoItem) -> Unit,
    onHome: () -> Unit,
) {
    val library by libraryViewModel.state.collectAsStateWithLifecycle()
    val kind = library.selected?.kind.orEmpty()
    DisposableEffect(kind) {
        onDispose { podcastViewModel.cancelPlaybackResolution() }
    }
    val artwork = TvLibraryArtwork(
        book = { libraryViewModel.coverUrl(it).orEmpty() },
        series = { libraryViewModel.seriesCoverUrl(it).orEmpty() },
        author = { libraryViewModel.authorCoverUrl(it).orEmpty() },
        audioGroup = musicViewModel::artworkUrl,
        track = musicViewModel::artworkUrl,
        video = videoViewModel::artworkUrl,
        podcast = podcastViewModel::artworkUrl,
        episode = podcastViewModel::artworkUrl,
    )
    val publicationActions = TvPublicationActions(
        openSeries = libraryViewModel::openSeries,
        openAuthor = libraryViewModel::openAuthor,
        read = libraryViewModel::readBook,
        loadMore = libraryViewModel::loadMoreVisible,
        setGrouping = libraryViewModel::setGrouping,
        selectBucket = libraryViewModel::selectBucket,
    )
    val baseAudioActions = TvAudioActions(
        openGroup = musicViewModel::openGroup,
        loadMore = musicViewModel::loadMore,
        setGrouping = musicViewModel::setGrouping,
        setLayout = musicViewModel::setLayout,
        selectBucket = musicViewModel::jumpToBucket,
    )
    val videoActions = TvVideoActions(
        openShow = videoViewModel::openShow,
        play = onPlayVideo,
        versions = videoViewModel::openVersions,
        setWatched = videoViewModel::setWatched,
        selectSeason = videoViewModel::selectSeason,
        loadMore = videoViewModel::loadMore,
        loadDetails = videoViewModel::loadDetails,
        openCollection = videoViewModel::openCollection,
    )
    val basePodcastActions = TvPodcastActions(
        openShow = podcastViewModel::openShow,
        setPlayed = podcastViewModel::setPlayed,
        setSort = podcastViewModel::setEpisodeSort,
        setFilter = podcastViewModel::setPlayedFilter,
        loadMore = podcastViewModel::loadMore,
    )
    when (kind) {
        "movies", "tv", "anime", "video" -> {
            val video by videoViewModel.state.collectAsStateWithLifecycle()
            val selected = library.selected
            val connectedConnection = selected?.let { connectedConnectionIdOf(it.id) }
            if (connectedConnection != null) {
                // Connected Jellyfin views collapse into one rail entry: its TV screen is the sectioned hub, and a
                // row opens the ordinary TV grid under that view's own id; Back returns to the hub.
                val hubLibraries = remember(library.allLibraries, library.visibleSourceLibraries, connectedConnection) {
                    library.connectedHubLibraries(connectedConnection)
                }
                val hubSections = remember(hubLibraries) { connectionHubSections(hubLibraries) }
                var openCatalog by remember(selected.id) { mutableStateOf<LibrarySummary?>(null) }
                val catalog = openCatalog
                val back = {
                    when {
                        // TV's show detail has no BackHandler of its own: close the show before the catalog so Back
                        // stops on the catalog grid instead of jumping to the hub with a series still selected.
                        video.collection != null -> videoViewModel.closeCollection()
                        video.selectedShow != null -> videoViewModel.closeShow()
                        catalog != null -> {
                            openCatalog = null
                            videoViewModel.clearLibrary()
                        }
                        else -> onHome()
                    }
                }
                BackHandler(onBack = back)
                if (catalog == null) {
                    val hubFocusKey = "hub:${selected.id}"
                    ConnectedConnectionHub(
                        sections = hubSections,
                        onOpen = { chosen ->
                            gridPositions.focus(hubFocusKey, chosen.id)
                            openCatalog = chosen
                            videoViewModel.openRoot(chosen.id, chosen.kind.lowercase())
                        },
                        title = selected.name,
                        initialFocusKey = gridPositions.focusedItem(hubFocusKey),
                        focusOnOpen = true,
                        onRowFocused = { key -> gridPositions.focus(hubFocusKey, key) },
                    )
                } else {
                    val screenLibrary = library.copy(
                        selected = selected.copy(
                            id = catalog.id,
                            name = video.collection?.name?.takeIf { it.isNotBlank() } ?: catalog.name,
                            kind = catalog.kind,
                            count = catalog.count,
                        ),
                    )
                    TvLibraryScreen(
                        screenLibrary, MusicState(), video, PodcastState(), libraryViewModel.authorizationHeader(), artwork,
                        TvLibraryActions(
                            TvNavigationActions(back, onSelectLibrary, videoViewModel::search, videoViewModel::retry),
                            publicationActions, baseAudioActions, videoActions, basePodcastActions,
                        ),
                        video.query,
                        gridPositions,
                    )
                }
            } else {
                // A Jellyfin connection's entry has no grid of its own: it lists the server's catalogs as rows, and a row
                // opens the ordinary TV grid under that catalog's own id and kind. Every other video library has no
                // sections, so this branch behaves exactly as it did before.
                val connectionId = library.selected?.id
                val sections = rememberJellyfinSections(connectionId)
                var openCatalog by remember(connectionId) { mutableStateOf<VideoCatalog?>(null) }
                val catalog = openCatalog
                LaunchedEffect(connectionId, catalog, sections) {
                    if (catalog == null && connectionId != null && sections.isEmpty()) {
                        videoViewModel.open(connectionId, library.selected?.kind.orEmpty().lowercase())
                    }
                }
                val isConnection = connectionId != null && jellyfinIsConnectionLibrary(connectionId)
                var tabSeries by remember(connectionId) { mutableStateOf(false) }
                val hasMovies = jellyfinBrowseHasTab(sections, series = false)
                val hasSeries = jellyfinBrowseHasTab(sections, series = true)
                // A tab is offered only when the server has something under it, and a tab that was asked for but emptied
                // falls back to the one that can still fill a page.
                val browseSeries = browseSeriesTab(tabSeries, hasMovies, hasSeries)
                val back = {
                    when {
                        // A collection's members sit one level below its catalog, so back leaves the members first.
                        video.collection != null -> videoViewModel.closeCollection()
                        catalog != null -> openCatalog = null
                        video.selectedShow != null -> videoViewModel.closeShow()
                        else -> onHome()
                    }
                }
                BackHandler(onBack = back)
                if (catalog == null && isConnection) {
                    val tabCatalogs = remember(sections, browseSeries) { jellyfinBrowseCatalogs(sections, browseSeries) }
                    val browse: BrowseViewModel = viewModel()
                    LaunchedEffect(connectionId) { browse.useConnection(connectionId.orEmpty()) }
                    val settings by browse.settings.collectAsStateWithLifecycle()
                    val loads by browse.rows.collectAsStateWithLifecycle()
                    val search by browse.search.collectAsStateWithLifecycle()
                    val page = remember(tabCatalogs, settings) { browsePage(tabCatalogs, settings) }
                    val (filters, catalogs) = page.filters to page.rows
                    // "Continue Playing" is asked again each time the page comes back to the front, because the player is
                    // another activity and a title that was just watched has moved. Filter catalogs are asked too: a title
                    // can be part-way through in a view that has no shelf.
                    val resumeByTab by browse.resume.collectAsStateWithLifecycle()
                    LifecycleResumeEffect(tabCatalogs, browseSeries) {
                        browse.loadContinue(tabCatalogs, browseSeries)
                        onPauseOrDispose {}
                    }
                    TvJellyfinBrowse(
                        connectionId = connectionId.orEmpty(),
                        title = library.selected?.name.orEmpty(),
                        movies = hasMovies,
                        seriesAvailable = hasSeries,
                        series = browseSeries,
                        onSeries = { tabSeries = it },
                        catalogs = catalogs,
                        filters = filters,
                        resume = resumeByTab[browseShelfKey(tabCatalogs, browseSeries)].orEmpty(),
                        video = video,
                        actions = videoActions,
                        auth = libraryViewModel.authorizationHeader(),
                        artwork = artwork.video,
                        onOpenCatalog = { chosen ->
                            openCatalog = chosen
                            videoViewModel.open(chosen.libraryId, chosen.kind)
                        },
                        onOpenShow = { chosen, show -> videoViewModel.openCatalogShow(chosen.libraryId, chosen.kind, show) },
                        onCloseShow = {
                            // Back from a series returns to the rows: the connection is a state reset and no request.
                            videoViewModel.open(connectionId, JELLYFIN_CONNECTION_KIND)
                        },
                        rows = TvBrowseRows(
                            loads = loads,
                            onNeed = browse::requestRow,
                            onRelease = browse::releaseRow,
                            search = search,
                            onSearch = { query ->
                                val movieCatalogs = jellyfinBrowseCatalogs(sections, false)
                                val seriesCatalogs = jellyfinBrowseCatalogs(sections, true)
                                browse.search(query, browseSearchTargets(movieCatalogs, seriesCatalogs, browseSeries), seriesCatalogs.map { it.libraryId }.toSet())
                            },
                            settings = settings,
                            editable = page.editable,
                            onToggle = browse::toggleRow,
                            onMove = { catalog, by -> browse.moveRow(page.editable, catalog, by) },
                        ),
                    )
                } else {
                    val screenLibrary = if (catalog != null && selected != null) {
                        library.copy(
                            selected = selected.copy(
                                id = catalog.libraryId,
                                // Inside a collection the header names the collection: two grids of covers under the same
                                // title would otherwise be indistinguishable.
                                name = video.collection?.name?.takeIf { it.isNotBlank() } ?: catalog.name,
                                kind = catalog.kind,
                                count = catalog.count,
                            ),
                        )
                    } else {
                        library
                    }
                    TvLibraryScreen(
                        screenLibrary, MusicState(), video, PodcastState(), libraryViewModel.authorizationHeader(), artwork,
                        TvLibraryActions(
                            TvNavigationActions(back, onSelectLibrary, videoViewModel::search, videoViewModel::retry),
                            publicationActions, baseAudioActions, videoActions, basePodcastActions,
                        ),
                        video.query,
                        gridPositions,
                    )
                }
            }
            // The list is only fetched when openVersions() was called, so browsing a library never asks for it.
            video.versionChoice?.let { choice ->
                VideoVersionDialog(
                    choice = choice,
                    television = true,
                    onPick = videoViewModel::playVersion,
                    onDismiss = videoViewModel::closeVersions,
                )
            }
        }
        "music", "audiobooks" -> {
            val music by musicViewModel.state.collectAsStateWithLifecycle()
            val back = {
                when {
                    music.selectedGroup != null -> musicViewModel.closeGroup()
                    music.selectedArtist != null -> musicViewModel.closeArtist()
                    else -> onHome()
                }
            }
            BackHandler(onBack = back)
            val audioActions = baseAudioActions.copy(
                play = { track ->
                    val queue = tvPlaybackTracks(music)
                    if (canPersistMusicPlaybackQueue(queue)) musicQueueViewModel.replace(queue)
                    playbackViewModel.play(queue, track, musicViewModel::playbackUrl)
                },
                playNext = { track ->
                    if (track.libraryKind == "music") musicQueueViewModel.playNext(track, playbackViewModel.state.value.current)
                    playbackViewModel.playNext(track, musicViewModel::playbackUrl)
                },
                addToQueue = { track ->
                    if (track.libraryKind == "music") musicQueueViewModel.append(track)
                    playbackViewModel.addToQueue(track, musicViewModel::playbackUrl)
                },
                toggleFavorite = musicViewModel::toggleFavorite,
            )
            TvLibraryScreen(
                library, music, VideoState(), PodcastState(), libraryViewModel.authorizationHeader(), artwork,
                TvLibraryActions(
                    TvNavigationActions(back, onSelectLibrary, musicViewModel::search, musicViewModel::retry),
                    publicationActions, audioActions, videoActions, basePodcastActions,
                ),
                music.query,
                gridPositions,
            )
        }
        "podcasts" -> {
            val podcasts by podcastViewModel.state.collectAsStateWithLifecycle()
            val back = { if (podcasts.selectedShow != null) podcastViewModel.closeShow() else onHome() }
            BackHandler(onBack = back)
            val podcastActions = basePodcastActions.copy(
                play = { episode ->
                    podcastViewModel.resolveForPlayback(episode) { resolved ->
                        val queue = podcasts.episodes.map {
                            if (it.libraryId == resolved.libraryId && it.id == resolved.id) resolved else it
                        }
                        playbackViewModel.play(
                            queue,
                            resolved,
                            podcastViewModel::playbackUrl,
                            (resolved.resumePositionSeconds * 1_000).toLong(),
                        )
                    }
                },
            )
            TvLibraryScreen(
                library, MusicState(), VideoState(), podcasts, libraryViewModel.authorizationHeader(), artwork,
                TvLibraryActions(
                    TvNavigationActions(back, onSelectLibrary, podcastViewModel::search, podcastViewModel::retry),
                    publicationActions, baseAudioActions, videoActions, podcastActions,
                ),
                podcasts.query,
                gridPositions,
            )
        }
        else -> {
            val back = {
                when (tvPublicationBackTarget(
                    hasCollection = library.selectedCollection != null,
                    hasSeries = library.selectedSeries != null || library.expandedSeries != null,
                    hasAuthor = library.selectedAuthor != null,
                )) {
                    TvPublicationBackTarget.Collection -> libraryViewModel.closeCollection()
                    TvPublicationBackTarget.Series -> libraryViewModel.closeSeries()
                    TvPublicationBackTarget.Author -> libraryViewModel.closeAuthor()
                    TvPublicationBackTarget.Home -> onHome()
                }
            }
            BackHandler(onBack = back)
            TvLibraryScreen(
                library, MusicState(), VideoState(), PodcastState(), libraryViewModel.authorizationHeader(), artwork,
                TvLibraryActions(
                    TvNavigationActions(back, onSelectLibrary, libraryViewModel::search, libraryViewModel::retry),
                    publicationActions, baseAudioActions, videoActions, basePodcastActions,
                ),
                library.query,
                gridPositions,
            )
        }
    }
}
