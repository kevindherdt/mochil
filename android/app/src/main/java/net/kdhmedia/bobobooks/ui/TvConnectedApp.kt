package net.kdhmedia.bobobooks.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.foundation.layout.Box
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.lifecycle.Lifecycle
import net.kdhmedia.bobobooks.audio.MusicViewModel
import net.kdhmedia.bobobooks.audio.MusicQueueViewModel
import net.kdhmedia.bobobooks.audio.canPersistMusicPlaybackQueue
import net.kdhmedia.bobobooks.auth.LoginViewModel
import net.kdhmedia.bobobooks.catalogue.LibrarySummary
import net.kdhmedia.bobobooks.catalogue.LibraryViewModel
import net.kdhmedia.bobobooks.dashboard.DashboardViewModel
import net.kdhmedia.bobobooks.playback.PlaybackViewModel
import net.kdhmedia.bobobooks.podcast.PodcastViewModel
import net.kdhmedia.bobobooks.update.AppUpdateViewModel
import net.kdhmedia.bobobooks.video.VideoItem
import net.kdhmedia.bobobooks.video.VideoViewModel
import net.kdhmedia.bobobooks.ui.theme.AppThemeSelection

private enum class TvRoute { Home, Library, NowPlaying, Settings }

internal enum class TvResumeRefresh { Libraries, Dashboard, VideoProgress }

internal fun tvResumeRefreshes(route: String, libraryKind: String): Set<TvResumeRefresh> = when (route) {
    "Home" -> setOf(TvResumeRefresh.Libraries, TvResumeRefresh.Dashboard)
    "Library" -> buildSet {
        add(TvResumeRefresh.Libraries)
        if (libraryKind in setOf("movies", "tv", "anime")) add(TvResumeRefresh.VideoProgress)
    }
    "Settings" -> setOf(TvResumeRefresh.Libraries)
    else -> emptySet()
}

@Composable
internal fun TvConnectedApp(
    loginViewModel: LoginViewModel,
    libraryViewModel: LibraryViewModel,
    musicViewModel: MusicViewModel,
    playbackViewModel: PlaybackViewModel,
    appUpdateViewModel: AppUpdateViewModel,
    podcastViewModel: PodcastViewModel,
    videoViewModel: VideoViewModel,
    dashboardViewModel: DashboardViewModel,
    musicQueueViewModel: MusicQueueViewModel,
    themeSelection: AppThemeSelection,
    onThemeSelection: (AppThemeSelection) -> Unit,
) {
    var route by rememberSaveable { mutableStateOf(TvRoute.Home) }
    var nowPlayingReturnRoute by rememberSaveable { mutableStateOf(TvRoute.Home) }
    var homeEntryFocus by rememberSaveable { mutableStateOf(TvHomeEntryFocus.Library) }
    var playbackDockVisible by remember { mutableStateOf(false) }
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) {
        tvResumeRefreshes(route.name, libraryViewModel.state.value.selected?.kind.orEmpty()).forEach { refresh ->
            when (refresh) {
                TvResumeRefresh.Libraries -> libraryViewModel.refreshLibrarySummaries()
                TvResumeRefresh.Dashboard -> dashboardViewModel.refresh()
                TvResumeRefresh.VideoProgress -> videoViewModel.refreshAfterPlayback()
            }
        }
    }
    val libraryGridPositions = remember { TvGridPositionStore() }
    val selectLibrary: (LibrarySummary) -> Unit = { selected ->
        libraryViewModel.select(selected)
        when (selected.kind) {
            "movies", "tv", "anime" -> videoViewModel.open(selected.id, selected.kind)
            "music", "audiobooks" -> {
                if (selected.kind == "music") musicQueueViewModel.ensureLoaded()
                musicViewModel.open(selected.id, selected.kind)
            }
            "podcasts" -> podcastViewModel.open(selected.id)
        }
    }
    val playVideo: (VideoItem) -> Unit = { item ->
        playbackViewModel.pause()
        videoViewModel.play(item)
    }

    Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
    Box(Modifier.fillMaxSize()) {
    RecordTvFirstFrame(route.name.lowercase())
    Box(Modifier.fillMaxSize().padding(bottom = if (route != TvRoute.NowPlaying && playbackDockVisible) 104.dp else 0.dp)) { when (route) {
        TvRoute.Settings -> TvSettingsRoute(loginViewModel, libraryViewModel, appUpdateViewModel, themeSelection, onThemeSelection) { route = TvRoute.Home }
        TvRoute.NowPlaying -> TvNowPlayingScreen(
            playbackViewModel = playbackViewModel,
            artworkUrl = { track -> if (track.libraryKind == "podcasts") podcastViewModel.artworkUrl(track) else musicViewModel.artworkUrl(track) },
            authorizationHeader = libraryViewModel.authorizationHeader(),
            onPersistQueue = { tracks ->
                if (canPersistMusicPlaybackQueue(tracks)) musicQueueViewModel.replace(tracks)
            },
            onBack = { route = nowPlayingReturnRoute },
        )
        TvRoute.Library -> TvLibraryRoute(
            libraryViewModel = libraryViewModel,
            musicViewModel = musicViewModel,
            musicQueueViewModel = musicQueueViewModel,
            playbackViewModel = playbackViewModel,
            podcastViewModel = podcastViewModel,
            videoViewModel = videoViewModel,
            gridPositions = libraryGridPositions,
            onSelectLibrary = selectLibrary,
            onPlayVideo = playVideo,
            onHome = { route = TvRoute.Home },
        )
        TvRoute.Home -> TvHomeRoute(
            libraryViewModel = libraryViewModel,
            musicViewModel = musicViewModel,
            playbackViewModel = playbackViewModel,
            podcastViewModel = podcastViewModel,
            videoViewModel = videoViewModel,
            dashboardViewModel = dashboardViewModel,
            onSelectLibrary = selectLibrary,
            entryFocus = homeEntryFocus,
            onEntryFocusChanged = { focused ->
                homeEntryFocus = homeEntryFocus.after(
                    if (focused == TvHomeEntryFocus.Settings) TvHomeFocusEvent.SettingsFocused else TvHomeFocusEvent.LibraryFocused,
                )
            },
            onOpenLibrary = { selected ->
                homeEntryFocus = homeEntryFocus.after(TvHomeFocusEvent.LibraryOpened)
                selectLibrary(selected)
                route = TvRoute.Library
            },
            onOpenSettings = {
                homeEntryFocus = homeEntryFocus.after(TvHomeFocusEvent.SettingsOpened)
                route = TvRoute.Settings
            },
            onPlayVideo = playVideo,
        )
    } }
    if (route != TvRoute.NowPlaying) TvPlaybackDock(
        playbackViewModel = playbackViewModel,
        artworkUrl = { track -> if (track.libraryKind == "podcasts") podcastViewModel.artworkUrl(track) else musicViewModel.artworkUrl(track) },
        authorizationHeader = libraryViewModel.authorizationHeader(),
        onVisibilityChanged = { playbackDockVisible = it },
    ) {
        nowPlayingReturnRoute = route
        route = TvRoute.NowPlaying
    }
    }
    }
}
