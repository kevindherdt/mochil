package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.gestures.snapping.rememberSnapFlingBehavior
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.foundation.focusGroup
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import net.kdhmedia.bobobooks.audio.AudioTrack
import net.kdhmedia.bobobooks.audio.identityKey
import net.kdhmedia.bobobooks.catalogue.BookSummary
import net.kdhmedia.bobobooks.catalogue.LibrarySummary
import net.kdhmedia.bobobooks.catalogue.catalogueItemIdentityKey
import net.kdhmedia.bobobooks.dashboard.ContinueListening
import net.kdhmedia.bobobooks.dashboard.DashboardState
import net.kdhmedia.bobobooks.video.VideoItem

internal enum class TvHomeEntryFocus { Library, Settings }

internal enum class TvHomeFocusEvent { LibraryFocused, SettingsFocused, LibraryOpened, SettingsOpened }

internal fun TvHomeEntryFocus.after(event: TvHomeFocusEvent): TvHomeEntryFocus = when (event) {
    TvHomeFocusEvent.LibraryFocused, TvHomeFocusEvent.LibraryOpened -> TvHomeEntryFocus.Library
    TvHomeFocusEvent.SettingsFocused, TvHomeFocusEvent.SettingsOpened -> TvHomeEntryFocus.Settings
}

internal fun effectiveTvHomeEntryFocus(requested: TvHomeEntryFocus, hasLibraries: Boolean): TvHomeEntryFocus =
    if (hasLibraries) requested else TvHomeEntryFocus.Settings

/** A hidden or removed selected library must never leave Home without a focus target. */
internal fun tvHomeLibraryFocusId(libraries: List<LibrarySummary>, selectedLibraryId: String?): String? =
    selectedLibraryId?.takeIf { selected -> libraries.any { it.id == selected } } ?: libraries.firstOrNull()?.id

/** Selection changes must re-run Home focus restoration only for the library rail. */
internal fun tvHomeEntryFocusKey(entry: TvHomeEntryFocus, libraryFocusId: String?): String =
    if (entry == TvHomeEntryFocus.Library) "library:${libraryFocusId.orEmpty()}" else "settings"

@Composable
internal fun TvHomeScreen(
    state: DashboardState,
    libraries: List<LibrarySummary>,
    selectedLibrary: LibrarySummary?,
    artworkUrl: (AudioTrack) -> String,
    videoArtworkUrl: (VideoItem) -> String,
    authorizationHeader: String?,
    onListen: (ContinueListening) -> Unit,
    onWatch: (VideoItem) -> Unit,
    onDismissListening: (ContinueListening) -> Unit,
    onDismissWatching: (VideoItem) -> Unit,
    onSelectLibrary: (LibrarySummary) -> Unit,
    onOpenLibrary: (LibrarySummary) -> Unit,
    onOpenSettings: () -> Unit,
    onRetry: () -> Unit,
    entryFocus: TvHomeEntryFocus = TvHomeEntryFocus.Library,
    onEntryFocusChanged: (TvHomeEntryFocus) -> Unit = {},
) {
    val retryFocus = remember { FocusRequester() }
    LaunchedEffect(state.error) { if (state.error != null) retryFocus.requestFocus() }
    LazyColumn(
        Modifier.fillMaxSize().onPreviewKeyEvent { event ->
            if (event.type != KeyEventType.KeyDown || event.nativeKeyEvent.repeatCount != 0) return@onPreviewKeyEvent false
            val direction = tvLibraryDirection(event.nativeKeyEvent.keyCode) ?: return@onPreviewKeyEvent false
            val current = libraries.indexOfFirst { it.id == selectedLibrary?.id }
            val next = adjacentLibraryIndex(current, libraries.size, direction)
            if (next < 0) return@onPreviewKeyEvent false
            onSelectLibrary(libraries[next])
            true
        },
        contentPadding = PaddingValues(horizontal = 44.dp, vertical = 18.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        item { TvLibrarySwitcher(libraries, selectedLibrary, onOpenLibrary, onOpenSettings, entryFocus, onEntryFocusChanged) }
        if (state.loading && state.listening.isEmpty() && state.watching.isEmpty()) {
            item { AccessibleLoadingIndicator("Loading Home", Modifier.fillMaxWidth().height(180.dp)) }
        } else if (state.error != null) {
            item {
                Column(
                    Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite },
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(14.dp),
                ) {
                    Text(state.error, style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Button(onClick = onRetry, modifier = Modifier.focusRequester(retryFocus).tvFocusBorder()) { Text("Try again") }
                }
            }
        } else if (state.listening.isEmpty() && state.watching.isEmpty()) {
            item { Text("Start something on BoboBooks and it will appear here.", style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurfaceVariant) }
        } else {
            if (state.watching.isNotEmpty()) item { TvSection("Continue watching", state.watching, { catalogueItemIdentityKey(it.libraryId, it.id) }, { videoArtworkUrl(it) }, { it.displayTitle }, { videoContext(it) }, authorizationHeader, onWatch, onDismissWatching, progress = VideoItem::progressFraction) }
            if (state.listening.isNotEmpty()) item { TvSection("Continue listening", state.listening, { it.track.identityKey }, { artworkUrl(it.track) }, { it.track.title }, { it.track.artist.ifBlank { "Unknown artist" } }, authorizationHeader, onOpen = onListen, onDismiss = onDismissListening, progress = { if (it.durationSeconds > 0) (it.positionSeconds / it.durationSeconds).toFloat().coerceIn(0f, 1f) else 0f }) }
        }
    }
}

@Composable
private fun TvLibrarySwitcher(
    libraries: List<LibrarySummary>,
    selectedLibrary: LibrarySummary?,
    onSelectLibrary: (LibrarySummary) -> Unit,
    onOpenSettings: () -> Unit,
    entryFocus: TvHomeEntryFocus,
    onEntryFocusChanged: (TvHomeEntryFocus) -> Unit,
) {
    val libraryFocus = remember { FocusRequester() }
    val settingsFocus = remember { FocusRequester() }
    val railState = rememberLazyListState()
    val effectiveEntryFocus = effectiveTvHomeEntryFocus(entryFocus, libraries.isNotEmpty())
    val libraryFocusId = tvHomeLibraryFocusId(libraries, selectedLibrary?.id)
    val entryFocusKey = tvHomeEntryFocusKey(effectiveEntryFocus, libraryFocusId)
    LaunchedEffect(entryFocusKey) {
        when (effectiveEntryFocus) {
            TvHomeEntryFocus.Library -> libraryFocus
            TvHomeEntryFocus.Settings -> settingsFocus
        }.requestFocus()
    }
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        LazyRow(
            modifier = Modifier.weight(1f).widthIn(max = 830.dp).focusRestorer().focusGroup(),
            state = railState,
            flingBehavior = rememberSnapFlingBehavior(railState),
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            items(libraries, key = LibrarySummary::id) { library ->
                TvLibraryButton(
                    library,
                    library.id == selectedLibrary?.id,
                    modifier = (if (library.id == libraryFocusId) Modifier.focusRequester(libraryFocus) else Modifier)
                        .onFocusChanged { if (it.isFocused) onEntryFocusChanged(TvHomeEntryFocus.Library) },
                ) { onSelectLibrary(library) }
            }
        }
        TvIconButton(
            Icons.Outlined.Settings,
            "Settings",
            onOpenSettings,
            Modifier.focusRequester(settingsFocus).onFocusChanged { if (it.isFocused) onEntryFocusChanged(TvHomeEntryFocus.Settings) },
        )
    }
}

@Composable
internal fun TvLibraryButton(library: LibrarySummary, selected: Boolean, modifier: Modifier = Modifier, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    val shape = RoundedCornerShape(12.dp)
    Card(
        onClick = onClick,
        modifier = modifier.width(146.dp).height(46.dp).onFocusChanged { focused = it.isFocused }
            .tvFocusVisual(focused, shape, selected),
        shape = shape,
        colors = CardDefaults.cardColors(containerColor = if (selected || focused) MaterialTheme.colorScheme.primaryContainer.copy(alpha = .72f) else MaterialTheme.colorScheme.surface),
    ) {
        Row(Modifier.fillMaxSize().padding(horizontal = 12.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(library.name, style = MaterialTheme.typography.titleSmall, fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

@Composable
private fun <T> TvSection(
    title: String,
    values: List<T>,
    itemKey: (T) -> Any,
    artwork: (T) -> String,
    itemTitle: (T) -> String,
    detail: (T) -> String,
    authorizationHeader: String?,
    onOpen: (T) -> Unit,
    onDismiss: ((T) -> Unit)? = null,
    progress: (T) -> Float = { 0f },
) {
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Text(title, style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.SemiBold)
        LazyRow(
            modifier = Modifier.focusRestorer().focusGroup(),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            items(values, key = itemKey) { value -> TvResumeCard(artwork(value), itemTitle(value), detail(value), authorizationHeader, progress(value), { onOpen(value) }, onDismiss?.let { dismiss -> { dismiss(value) } }) }
        }
    }
}

@Composable
private fun TvResumeCard(artwork: String, title: String, detail: String, authorizationHeader: String?, progress: Float, onClick: () -> Unit, onDismiss: (() -> Unit)? = null) {
    var focused by remember { mutableStateOf(false) }
    var menuExpanded by remember { mutableStateOf(false) }
    val shape = RoundedCornerShape(14.dp)
    androidx.compose.foundation.layout.Box {
        Card(
            modifier = Modifier.width(246.dp).height(88.dp).onFocusChanged { focused = it.isFocused }
                .tvRemoteLongPress(onDismiss != null) { menuExpanded = true }
                .tvFocusVisual(focused, shape),
            shape = shape,
            colors = CardDefaults.cardColors(containerColor = if (focused) MaterialTheme.colorScheme.primaryContainer.copy(alpha = .62f) else MaterialTheme.colorScheme.surface),
        ) {
            Row(
                Modifier.fillMaxSize().combinedClickable(
                    onClickLabel = "Open $title",
                    onLongClickLabel = if (onDismiss == null) null else "More options",
                    role = Role.Button,
                    onClick = onClick,
                    onLongClick = onDismiss?.let { { menuExpanded = true } },
                ).semantics {
                    if (onDismiss != null) customActions = listOf(CustomAccessibilityAction("Remove from Home") {
                        onDismiss()
                        true
                    })
                },
                verticalAlignment = Alignment.CenterVertically,
            ) {
                androidx.compose.foundation.layout.Box(Modifier.size(88.dp)) {
                    AuthenticatedArtwork(artwork, authorizationHeader, title, Modifier.fillMaxSize())
                    if (progress > 0f) LinearProgressIndicator(
                        progress = { progress.coerceIn(0f, 1f) },
                        modifier = Modifier.fillMaxWidth().height(4.dp).align(Alignment.BottomCenter),
                    )
                }
                Column(Modifier.weight(1f).padding(10.dp), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                    Text(title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Medium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Text(detail, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
        }
        if (onDismiss != null) TvContextDropdownMenu(expanded = menuExpanded, onDismissRequest = { menuExpanded = false }) {
            DropdownMenuItem(text = { Text("Remove from Home") }, modifier = Modifier.tvFocusBorder(), onClick = {
                menuExpanded = false
                onDismiss()
            })
        }
    }
}

private fun videoContext(item: VideoItem): String = listOfNotNull(
    item.show.takeIf(String::isNotBlank),
    item.episode.takeIf { it > 0 }?.let { "S${item.season}E$it" },
).joinToString(" · ").ifBlank { "${(item.progressFraction * 100).toInt()}% watched" }
