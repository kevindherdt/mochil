package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.Row
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.flow.StateFlow
import net.kdhmedia.mochil.audio.AudioGroup
import net.kdhmedia.mochil.audio.AudioTrack
import net.kdhmedia.mochil.audio.MusicGrouping
import net.kdhmedia.mochil.audio.MusicLayout
import net.kdhmedia.mochil.audio.MusicState
import net.kdhmedia.mochil.catalogue.BookStatusFilter
import net.kdhmedia.mochil.catalogue.BookSummary
import net.kdhmedia.mochil.catalogue.showsStatusChips
import net.kdhmedia.mochil.catalogue.AuthorSummary
import net.kdhmedia.mochil.catalogue.DownloadQueueItem
import net.kdhmedia.mochil.catalogue.LibraryState
import net.kdhmedia.mochil.catalogue.LibrarySummary
import net.kdhmedia.mochil.catalogue.PublicationCollection
import net.kdhmedia.mochil.catalogue.PublicationGrouping
import net.kdhmedia.mochil.catalogue.PublicationLayout
import net.kdhmedia.mochil.catalogue.SeriesSummary
import net.kdhmedia.mochil.catalogue.connectedConnectionIdOf
import net.kdhmedia.mochil.catalogue.connectedHubLibraries
import net.kdhmedia.mochil.catalogue.connectionHubSections
import net.kdhmedia.mochil.catalogue.isPublicationLibrary
import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoShow
import net.kdhmedia.mochil.video.VideoState

data class VideoBindings(
    val state: VideoState,
    val open: (String, String) -> Unit,
    val openRoot: (String, String) -> Unit = open,
    val clearLibrary: () -> Unit = {},
    val artworkUrl: (String) -> String,
    val authorizationHeader: String?,
    val openShow: (VideoShow) -> Unit,
    val closeShow: () -> Unit,
    val selectSeason: (Int) -> Unit,
    val setLayout: (net.kdhmedia.mochil.video.VideoLayout) -> Unit,
    val setSearchOpen: (Boolean) -> Unit,
    val search: (String) -> Unit,
    val play: (VideoItem) -> Unit,
    val dismissContinueWatching: (VideoItem) -> Unit,
    val setWatched: (VideoItem, Boolean) -> Unit,
    val loadMoreShows: () -> Unit,
    val loadMoreItems: () -> Unit,
    val retry: () -> Unit,
    val loadMovieDetails: (VideoItem) -> Unit = {},
    val openVersions: (VideoItem) -> Unit = {},
    val pickVersion: (net.kdhmedia.mochil.video.source.VideoPlaybackVersion) -> Unit = {},
    val closeVersions: () -> Unit = {},
    val openCatalogShow: (VideoCatalog, VideoShow) -> Unit = { _, _ -> },
    val openCollection: (VideoItem) -> Unit = {},
    val closeCollection: () -> Unit = {},
)

@Composable
fun LibraryScreen(
    state: LibraryState,
    musicState: MusicState,
    podcasts: PodcastBindings,
    videos: VideoBindings,
    wiki: WikiBindings,
    coverUrl: (BookSummary) -> String?,
    seriesCoverUrl: (SeriesSummary) -> String?,
    authorCoverUrl: (AuthorSummary) -> String?,
    collectionCoverUrl: (PublicationCollection) -> String?,
    authorizationHeader: String?,
    onSelectLibrary: (LibrarySummary) -> Unit,
    onPublicationGrouping: (PublicationGrouping) -> Unit,
    onPublicationSort: (String) -> Unit,
    onPublicationLayout: (PublicationLayout) -> Unit,
    onOpenSeries: (SeriesSummary) -> Unit,
    onCloseSeries: () -> Unit,
    onOpenAuthor: (AuthorSummary) -> Unit,
    onCloseAuthor: () -> Unit,
    onOpenCollection: (net.kdhmedia.mochil.catalogue.PublicationCollection) -> Unit,
    onCloseCollection: () -> Unit,
    onRetrySeries: () -> Unit,
    onReadBook: (BookSummary) -> Unit,
    onQueueBook: (BookSummary) -> Unit,
    downloadQueue: StateFlow<List<DownloadQueueItem>>,
    onCloseBook: () -> Unit,
    onSearchPublications: (String) -> Unit,
    onPublicationBucket: (String) -> Unit,
    onDownloadedOnly: (Boolean) -> Unit,
    publicationCollections: PublicationCollectionActions,
    onLoadMore: () -> Unit,
    onRetry: () -> Unit,
    onOpenMusic: (String, String) -> Unit,
    audioArtworkUrl: (AudioTrack) -> String,
    audioGroupArtworkUrl: (AudioGroup) -> String,
    onOpenAudioGroup: (AudioGroup) -> Unit,
    onOpenAudioAlbum: (AudioGroup) -> Unit,
    onCloseAudioGroup: () -> Unit,
    onCloseAudioArtist: () -> Unit,
    onMusicGrouping: (MusicGrouping) -> Unit,
    onMusicLayout: (MusicLayout) -> Unit,
    onSearchMusic: (String) -> Unit,
    onDownloadedMusicOnly: (Boolean) -> Unit,
    onFavoriteMusicOnly: (Boolean) -> Unit,
    onShowAllMusic: () -> Unit,
    onToggleMusicDownload: (AudioTrack) -> Unit,
    onToggleMusicFavorite: (AudioTrack) -> Unit,
    onPlayMusicNext: (AudioTrack) -> Unit,
    onAddMusicToQueue: (AudioTrack) -> Unit,
    musicPlaylists: MusicPlaylistBindings,
    onDownloadMusicGroup: () -> Unit,
    onQueueMusicGroup: (List<AudioTrack>, Boolean) -> Unit,
    onPlayMusicGroup: (List<AudioTrack>, Boolean) -> Unit,
    onPlayMusicArtist: (Boolean) -> Unit,
    onLoadMoreAudio: () -> Unit,
    onRetryAudio: () -> Unit,
    onPlayAudio: (AudioTrack) -> Unit,
    showCollections: Boolean,
    onOpenCollections: () -> Unit,
    onStatusFilter: (BookStatusFilter) -> Unit,
) {
    LibraryHeaderFrame(state, onSelectLibrary, onRetry, onStatusFilter) {
            when {
                state.initialLoading -> AccessibleLoadingIndicator("Loading libraries", Modifier.fillMaxSize())
                state.error != null && state.books.isEmpty() && state.series.isEmpty() && state.authors.isEmpty() -> CenteredStatus {
                    Text(state.error, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Button(onClick = onRetry) { Text("Try again") }
                }
                state.selected?.kind?.lowercase() in setOf("music", "audiobooks") -> {
                    val selected = requireNotNull(state.selected)
                    LaunchedEffect(selected.id) { onOpenMusic(selected.id, selected.kind.lowercase()) }
                    MusicScreen(
                        musicState, audioArtworkUrl, audioGroupArtworkUrl, authorizationHeader,
                        onPlayAudio, onOpenAudioGroup, onOpenAudioAlbum, onCloseAudioGroup, onCloseAudioArtist, onMusicGrouping,
                        onMusicLayout, onLoadMoreAudio, onRetryAudio,
                        onSearchMusic, onDownloadedMusicOnly, onFavoriteMusicOnly, onShowAllMusic, onToggleMusicDownload, onToggleMusicFavorite, onPlayMusicNext, onAddMusicToQueue, onDownloadMusicGroup, musicPlaylists, onQueueMusicGroup, onPlayMusicGroup, onPlayMusicArtist,
                    )
                }
                state.selected?.kind?.lowercase() == "podcasts" -> {
                    val selected = requireNotNull(state.selected)
                    LaunchedEffect(selected.id) { podcasts.open(selected.id) }
                    PodcastScreen(
                        podcasts.state, podcasts.showArtworkUrl, podcasts.episodeArtworkUrl, authorizationHeader,
                        podcasts.openShow, podcasts.closeShow, podcasts.setLayout, podcasts.search, podcasts.setPlayedFilter, podcasts.setEpisodeSort, podcasts.setPlayed,
                        podcasts.play, podcasts.toggleDownload, podcasts.loadMore, podcasts.retry, podcasts.subscribe, podcasts.unsubscribe,
                        podcasts.discover, podcasts.clearDiscovery, podcasts.discoveryArtworkUrl, podcasts.refreshShow, podcasts.updatePolicy,
                        podcasts.devicePolicy, podcasts.updateDevicePolicy,
                    )
                }
                state.selected?.kind?.lowercase() in setOf("movies", "tv", "anime", "video", "videos") -> {
                    val selected = requireNotNull(state.selected)
                    val grid: @Composable () -> Unit = {
                        VideoScreen(
                            videos.state, videos.artworkUrl, videos.authorizationHeader, videos.openShow, videos.closeShow,
                            videos.selectSeason, videos.setLayout, videos.setSearchOpen, videos.search, videos.play, videos.dismissContinueWatching, videos.setWatched, videos.loadMoreShows, videos.loadMoreItems, videos.retry, videos.loadMovieDetails, videos.openVersions, videos.pickVersion, videos.closeVersions,
                            onOpenCollection = videos.openCollection, onCloseCollection = videos.closeCollection,
                        )
                    }
                    val connectedConnection = connectedConnectionIdOf(selected.id)
                    if (connectedConnection != null) {
                        // Connected Jellyfin views collapse into one rail entry: its screen is the sectioned hub,
                        // and a row opens the existing video/show library screen under that view's own id.
                        val hubLibraries = remember(state.allLibraries, state.visibleSourceLibraries, connectedConnection) {
                            state.connectedHubLibraries(connectedConnection)
                        }
                        val hubSections = remember(hubLibraries) { connectionHubSections(hubLibraries) }
                        var openCatalog by remember(selected.id) { mutableStateOf<LibrarySummary?>(null) }
                        val catalog = openCatalog
                        if (catalog == null) {
                            ConnectedConnectionHub(
                                sections = hubSections,
                                onOpen = { library ->
                                    openCatalog = library
                                    videos.openRoot(library.id, library.kind.lowercase())
                                },
                            )
                        } else {
                            val leaveCatalog = {
                                openCatalog = null
                                videos.clearLibrary()
                            }
                            BackHandler { leaveCatalog() }
                            Column(Modifier.fillMaxSize()) {
                                CatalogBackBar(
                                    name = catalog.name,
                                    backLabel = "Back to ${selected.name}",
                                    onBack = leaveCatalog,
                                )
                                Box(Modifier.weight(1f)) { grid() }
                            }
                        }
                    } else {
                        // A Jellyfin connection is a list of catalogs, not a catalogue: its entry draws the catalogs as
                        // rows, and a row then opens the same VideoScreen for that catalog's own library id. Nothing in
                        // the grid changes — only what the entry shows before a catalog is chosen.
                        val sections = rememberJellyfinSections(selected.id)
                        var openCatalog by remember(selected.id) { mutableStateOf<VideoCatalog?>(null) }
                        LaunchedEffect(selected.id, openCatalog, sections) {
                            // A connection's own id is not a catalog, so it is never asked for items: its entry only lists
                            // its catalogs, and a catalog is opened with its own id.
                            if (openCatalog == null && sections.isEmpty()) videos.open(selected.id, selected.kind.lowercase())
                        }
                        if (sections.isEmpty()) grid() else {
                            JellyfinConnectionPage(selected.id, selected.kind.lowercase(), sections, videos, openCatalog, { openCatalog = it }, grid)
                        }
                    }
                }
                state.selected?.kind?.lowercase() == "vault" -> {
                    val selected = requireNotNull(state.selected)
                    LaunchedEffect(selected.id) { wiki.open(selected.id) }
                    WikiScreen(wiki)
                }
                state.selected?.isPublicationLibrary() == true -> PublicationScreen(
                    state = state,
                    coverUrl = coverUrl,
                    seriesCoverUrl = seriesCoverUrl,
                    authorCoverUrl = authorCoverUrl,
                    collectionCoverUrl = collectionCoverUrl,
                    authorizationHeader = authorizationHeader,
                    onGrouping = onPublicationGrouping,
                    onSort = onPublicationSort,
                    onLayout = onPublicationLayout,
                    onOpenSeries = onOpenSeries,
                    onCloseSeries = onCloseSeries,
                    onOpenAuthor = onOpenAuthor,
                    onCloseAuthor = onCloseAuthor,
                    onOpenCollection = onOpenCollection,
                    onCloseCollection = onCloseCollection,
                    onRetrySeries = onRetrySeries,
                    onReadBook = onReadBook,
                    onQueueBook = onQueueBook,
                    downloadQueue = downloadQueue,
                    onCloseBook = onCloseBook,
                    onSearch = onSearchPublications,
                    onBucket = onPublicationBucket,
                    onDownloadedOnly = onDownloadedOnly,
                    collectionActions = publicationCollections,
                    onLoadMore = onLoadMore,
                    onRetry = onRetry,
                    onShowAll = { onStatusFilter(BookStatusFilter.All) },
                    onOpenCollections = onOpenCollections.takeIf { showCollections },
                )
                state.selected != null -> CenteredStatus {
                    Text("${state.selected.name} is connected.", style = MaterialTheme.typography.titleMedium)
                    Text("Native ${state.selected.kind} browsing is coming next.", color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                else -> CenteredStatus { Text("No libraries are available.", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            }
    }
}

/**
 * The Library screen's frame: the header, and the slot through which the screen below hands its search and layout buttons up to
 * the header's row of tools (it cannot draw them there itself, so they travel as data). Kept apart from [LibraryScreen]'s sixty
 * bindings so the plumbing can be tested with a single button.
 */
@Composable
internal fun LibraryHeaderFrame(
    state: LibraryState,
    onSelectLibrary: (LibrarySummary) -> Unit,
    onRetry: () -> Unit,
    onStatusFilter: (BookStatusFilter) -> Unit,
    content: @Composable () -> Unit,
) {
    var headerActions by remember { mutableStateOf<List<HeaderAction>?>(null) }
    val expandedNavigation = LocalExpandedMobileNavigation.current
    // Two-pane: the list stays visible beside the open book, so its chips must stay too.
    val twoPane = LocalConfiguration.current.screenWidthDp >= PUBLICATION_TWO_PANE_MIN_WIDTH_DP
    val headerSlot = remember(expandedNavigation) { if (expandedNavigation) null else { content: List<HeaderAction>? -> headerActions = content } }
    androidx.compose.runtime.CompositionLocalProvider(LocalHeaderActions provides headerSlot) {
        Column(Modifier.fillMaxSize()) {
            val statusChips = if (state.showsStatusChips(keepDetailFilters = twoPane)) StatusChips(state.status, state.statusCounts, onStatusFilter) else null
            val offline = if (state.offlineOnly) listOfNotNull("Offline · local downloads only", state.offlineDiagnostic).joinToString("\n") else null
            LibraryHeader(
                state.libraries, state.selected, onSelectLibrary, statusChips, headerActions, offline, onRetry,
                Modifier.padding(horizontal = MOBILE_CONTENT_GUTTER), switcher = !expandedNavigation, toolsRow = state.selected?.showsToolsInHeader() == true,
            )
            content()
        }
    }
}

/** Shelves whose screen hands its search and layout buttons up to the header; the music screen keeps its own controls. */
private fun LibrarySummary.showsToolsInHeader(): Boolean =
    isPublicationLibrary() || kind.lowercase() in setOf("podcasts", "movies", "tv", "anime", "video", "videos")

@Composable
private fun CenteredStatus(content: @Composable ColumnScope.() -> Unit) {
    Surface(Modifier.fillMaxSize()) {
        Column(
            Modifier.fillMaxSize().padding(32.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp, Alignment.CenterVertically),
            horizontalAlignment = Alignment.CenterHorizontally,
            content = content,
        )
    }
}
