package net.kdhmedia.bobobooks.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.PermanentNavigationDrawer
import androidx.compose.material3.Scaffold
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import net.kdhmedia.bobobooks.playback.PlaybackViewModel
import net.kdhmedia.bobobooks.catalogue.LibrarySummary

internal enum class MobileShellDestination { Home, Library, Saved, Sources, Settings }

internal fun handlesMobileShellBack(destination: MobileShellDestination): Boolean =
    destination != MobileShellDestination.Home

internal fun mobileShellBackTarget(destination: MobileShellDestination, returnDestination: MobileShellDestination): MobileShellDestination =
    when (destination) {
        MobileShellDestination.Home -> MobileShellDestination.Home
        MobileShellDestination.Library -> MobileShellDestination.Home
        MobileShellDestination.Saved, MobileShellDestination.Sources, MobileShellDestination.Settings ->
            returnDestination.takeIf { it == MobileShellDestination.Home || it == MobileShellDestination.Library }
                ?: MobileShellDestination.Home
    }

internal fun mobileShellAuxiliaryReturn(current: MobileShellDestination, previous: MobileShellDestination): MobileShellDestination =
    current.takeIf { it == MobileShellDestination.Home || it == MobileShellDestination.Library }
        ?: previous.takeIf { it == MobileShellDestination.Home || it == MobileShellDestination.Library }
        ?: MobileShellDestination.Home

@Composable
fun AppShell(
    forceLibrary: Boolean,
    playbackViewModel: PlaybackViewModel,
    expandedPlayer: @Composable (expanded: Boolean, panel: String, onPanel: (String) -> Unit, onDismiss: () -> Unit) -> Unit,
    showSaved: Boolean,
    showSources: Boolean,
    libraries: List<LibrarySummary>,
    selectedLibrary: LibrarySummary?,
    onSelectLibrary: (LibrarySummary) -> Unit,
    dashboard: @Composable (onOpenSettings: () -> Unit, onOpenLibrary: () -> Unit, onOpenSaved: () -> Unit, onOpenSources: () -> Unit) -> Unit,
    library: @Composable (onOpenSettings: () -> Unit, onOpenHome: () -> Unit, onOpenSaved: () -> Unit, onOpenSources: () -> Unit) -> Unit,
    saved: @Composable (onBack: () -> Unit) -> Unit,
    sources: @Composable (onBack: () -> Unit) -> Unit,
    settings: @Composable (onBack: () -> Unit) -> Unit,
) {
    var destination by rememberSaveable { mutableStateOf(MobileShellDestination.Home) }
    var returnDestination by rememberSaveable { mutableStateOf(MobileShellDestination.Home) }
    var playerExpanded by rememberSaveable { mutableStateOf(false) }
    var playerPanel by rememberSaveable { mutableStateOf("player") }
    LaunchedEffect(forceLibrary) {
        if (forceLibrary && destination == MobileShellDestination.Home) {
            destination = MobileShellDestination.Library
            returnDestination = MobileShellDestination.Library
        }
    }
    LaunchedEffect(showSaved, showSources) {
        if ((!showSaved && destination == MobileShellDestination.Saved) ||
            (!showSources && destination == MobileShellDestination.Sources)
        ) destination = mobileShellBackTarget(destination, returnDestination)
    }
    val openAuxiliary: (MobileShellDestination) -> Unit = { target ->
        returnDestination = mobileShellAuxiliaryReturn(destination, returnDestination)
        destination = target
    }
    val navigateBack: () -> Unit = { destination = mobileShellBackTarget(destination, returnDestination) }
    BackHandler(enabled = handlesMobileShellBack(destination), onBack = navigateBack)
    val openHome = { destination = MobileShellDestination.Home }
    val openLibrary: (LibrarySummary) -> Unit = { library ->
        onSelectLibrary(library)
        destination = MobileShellDestination.Library
    }
    val openSaved = { openAuxiliary(MobileShellDestination.Saved) }
    val openSources = { openAuxiliary(MobileShellDestination.Sources) }
    val openSettings = { openAuxiliary(MobileShellDestination.Settings) }
    val content: @Composable () -> Unit = {
            when (destination) {
                MobileShellDestination.Home -> dashboard(
                    openSettings,
                    { destination = MobileShellDestination.Library },
                    openSaved,
                    openSources,
                )
                MobileShellDestination.Library -> library(
                    openSettings,
                    openHome,
                    openSaved,
                    openSources,
                )
                MobileShellDestination.Saved -> saved(navigateBack)
                MobileShellDestination.Sources -> sources(navigateBack)
                MobileShellDestination.Settings -> settings(navigateBack)
            }
    }
    Scaffold(bottomBar = { MobileMiniPlayerHost(playbackViewModel) { playerExpanded = true } }) { padding ->
        BoxWithConstraints(Modifier.fillMaxSize().padding(padding)) {
            val expanded = usesExpandedMobileNavigation(maxWidth.value.toInt())
            if (expanded) {
                CompositionLocalProvider(LocalExpandedMobileNavigation provides true) {
                    PermanentNavigationDrawer(
                        drawerContent = {
                            ExpandedMobileNavigation(destination, libraries, selectedLibrary, showSaved, showSources, openHome, openLibrary, openSaved, openSources, openSettings)
                        },
                    ) { content() }
                }
            } else {
                Column(Modifier.fillMaxSize()) {
                    if (destination != MobileShellDestination.Home && destination != MobileShellDestination.Library) {
                        Box(Modifier.padding(horizontal = MOBILE_CONTENT_GUTTER)) {
                            MobileLibraryRail(libraries, selectedLibrary, destination, openHome, showSaved, showSources, openSaved, openSources, openSettings, openLibrary)
                        }
                    }
                    Box(Modifier.weight(1f)) { content() }
                }
            }
        }
    }
    expandedPlayer(playerExpanded, playerPanel, { playerPanel = it }) {
        playerExpanded = false
        playerPanel = "player"
    }
}
