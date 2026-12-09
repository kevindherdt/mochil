package net.kdhmedia.mochil.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import net.kdhmedia.mochil.audio.MusicViewModel
import net.kdhmedia.mochil.catalogue.LibraryCategory
import net.kdhmedia.mochil.catalogue.LibraryKind
import net.kdhmedia.mochil.catalogue.LibraryViewModel
import net.kdhmedia.mochil.dashboard.DashboardViewModel
import net.kdhmedia.mochil.playback.PlaybackViewModel
import net.kdhmedia.mochil.podcast.PodcastViewModel
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoShelfRequest
import net.kdhmedia.mochil.video.VideoViewModel

/** Owns TV Home state, resume actions, and entry-focus restoration. */
@Composable
internal fun TvHomeRoute(
    libraryViewModel: LibraryViewModel,
    musicViewModel: MusicViewModel,
    playbackViewModel: PlaybackViewModel,
    podcastViewModel: PodcastViewModel,
    videoViewModel: VideoViewModel,
    dashboardViewModel: DashboardViewModel,
    focusRail: () -> Unit,
    onPlayVideo: (VideoItem) -> Unit,
) {
    val dashboard by dashboardViewModel.state.collectAsStateWithLifecycle()
    val libraries by libraryViewModel.state.collectAsStateWithLifecycle()
    // Home reads as a streaming service only if it fills with the libraries' newest titles, not just the two resume
    // rows; the rail's video libraries decide which rows exist, so a disabled or removed library takes its row with it.
    val shelfRequests = remember(libraries.allLibraries) {
        libraries.allLibraries
            .filter { LibraryKind.fromWire(it.kind).category == LibraryCategory.Video }
            .map { VideoShelfRequest(it.id, it.name) }
    }
    LaunchedEffect(shelfRequests) { videoViewModel.loadShelves(shelfRequests) }
    val shelves by videoViewModel.shelves.collectAsStateWithLifecycle()
    TvHomeScreen(
        state = dashboard,
        shelves = shelves,
        artworkUrl = {
            if (it.libraryKind == "podcasts") podcastViewModel.artworkUrl(it)
            else musicViewModel.artworkUrl(it)
        },
        videoArtworkUrl = { videoViewModel.artworkUrl(it.artworkPath) },
        videoBackdropUrl = { item -> item.backdropPath.takeIf(String::isNotBlank)?.let(videoViewModel::artworkUrl).orEmpty() },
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
        onRetry = dashboardViewModel::refresh,
        focusRail = focusRail,
    )
}
