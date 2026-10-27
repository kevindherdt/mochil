package net.kdhmedia.bobobooks.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import net.kdhmedia.bobobooks.audio.MusicViewModel
import net.kdhmedia.bobobooks.catalogue.LibrarySummary
import net.kdhmedia.bobobooks.catalogue.LibraryShellProjection
import net.kdhmedia.bobobooks.catalogue.LibraryViewModel
import net.kdhmedia.bobobooks.catalogue.shellProjection
import net.kdhmedia.bobobooks.dashboard.DashboardViewModel
import net.kdhmedia.bobobooks.playback.PlaybackViewModel
import net.kdhmedia.bobobooks.podcast.PodcastViewModel
import net.kdhmedia.bobobooks.video.VideoItem
import net.kdhmedia.bobobooks.video.VideoViewModel
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map

/** Owns TV Home state, resume actions, and entry-focus restoration. */
@Composable
internal fun TvHomeRoute(
    libraryViewModel: LibraryViewModel,
    musicViewModel: MusicViewModel,
    playbackViewModel: PlaybackViewModel,
    podcastViewModel: PodcastViewModel,
    videoViewModel: VideoViewModel,
    dashboardViewModel: DashboardViewModel,
    onSelectLibrary: (LibrarySummary) -> Unit,
    onOpenLibrary: (LibrarySummary) -> Unit,
    onOpenSettings: () -> Unit,
    entryFocus: TvHomeEntryFocus,
    onEntryFocusChanged: (TvHomeEntryFocus) -> Unit,
    onPlayVideo: (VideoItem) -> Unit,
) {
    // TV Home renders only the selector. Catalogue paging, filters, and group
    // details must not recompose every dashboard rail in the background.
    val shellLibrariesFlow = remember(libraryViewModel) {
        libraryViewModel.state
            .map { state -> state.shellProjection() }
            .distinctUntilChanged()
    }
    val shellLibraries by shellLibrariesFlow.collectAsStateWithLifecycle(
        initialValue = LibraryShellProjection(),
    )
    val dashboard by dashboardViewModel.state.collectAsStateWithLifecycle()
    TvHomeScreen(
        state = dashboard,
        libraries = shellLibraries.libraries,
        selectedLibrary = shellLibraries.selected,
        artworkUrl = {
            if (it.libraryKind == "podcasts") podcastViewModel.artworkUrl(it)
            else musicViewModel.artworkUrl(it)
        },
        videoArtworkUrl = { videoViewModel.artworkUrl(it.artworkPath) },
        authorizationHeader = libraryViewModel.authorizationHeader(),
        onListen = { item ->
            dashboardViewModel.resolveListening(item) { track ->
                playbackViewModel.play(
                    listOf(track),
                    track,
                    if (track.libraryKind == "podcasts") podcastViewModel::playbackUrl else musicViewModel::playbackUrl,
                    (track.resumePositionSeconds * 1_000).toLong(),
                )
            }
        },
        onWatch = onPlayVideo,
        onDismissListening = dashboardViewModel::dismissListening,
        onDismissWatching = dashboardViewModel::dismissWatching,
        onSelectLibrary = onSelectLibrary,
        onOpenLibrary = onOpenLibrary,
        onOpenSettings = onOpenSettings,
        onRetry = dashboardViewModel::refresh,
        entryFocus = entryFocus,
        onEntryFocusChanged = onEntryFocusChanged,
    )
}
