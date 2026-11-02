package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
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

@Composable
internal fun TvHomeScreen(
    state: DashboardState,
    artworkUrl: (AudioTrack) -> String,
    videoArtworkUrl: (VideoItem) -> String,
    authorizationHeader: String?,
    onListen: (ContinueListening) -> Unit,
    onWatch: (VideoItem) -> Unit,
    onDismissListening: (ContinueListening) -> Unit,
    onDismissWatching: (VideoItem) -> Unit,
    onRetry: () -> Unit,
    focusRail: () -> Unit,
) {
    val retryFocus = remember { FocusRequester() }
    val firstFocus = remember { FocusRequester() }
    val empty = state.listening.isEmpty() && state.watching.isEmpty()
    // Open on the first thing to resume; with nothing to resume (or a failed load) the rail is the place to be.
    LaunchedEffect(state.error, state.loading, empty) {
        when {
            state.error != null -> retryFocus.requestFocus()
            state.loading && empty -> Unit
            empty -> focusRail()
            else -> runCatching { firstFocus.requestFocus() }
        }
    }
    LazyColumn(
        Modifier.fillMaxSize().focusRestorer().focusGroup(),
        contentPadding = PaddingValues(start = 12.dp, end = 44.dp, top = 24.dp, bottom = 40.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp),
    ) {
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
            val heroWatching = state.watching.firstOrNull()
            val heroListening = state.listening.firstOrNull().takeIf { heroWatching == null }
            if (heroWatching != null) item(key = "hero") { TvHeroCard("Continue watching", videoArtworkUrl(heroWatching), heroWatching.displayTitle, videoContext(heroWatching), authorizationHeader, heroWatching.progressFraction, { onWatch(heroWatching) }, { onDismissWatching(heroWatching) }, Modifier.focusRequester(firstFocus)) }
            if (heroListening != null) item(key = "hero") { TvHeroCard("Continue listening", artworkUrl(heroListening.track), heroListening.track.title, heroListening.track.artist.ifBlank { "Unknown artist" }, authorizationHeader, listeningFraction(heroListening), { onListen(heroListening) }, { onDismissListening(heroListening) }, Modifier.focusRequester(firstFocus), square = true) }
            val moreWatching = if (heroWatching != null) state.watching.drop(1) else state.watching
            val moreListening = if (heroListening != null) state.listening.drop(1) else state.listening
            if (moreWatching.isNotEmpty()) item(key = "watching") { TvSection("Continue watching", moreWatching, { catalogueItemIdentityKey(it.libraryId, it.id) }, { videoArtworkUrl(it) }, { it.displayTitle }, { videoContext(it) }, authorizationHeader, onWatch, onDismissWatching, progress = VideoItem::progressFraction) }
            if (moreListening.isNotEmpty()) item(key = "listening") { TvSection("Continue listening", moreListening, { it.track.identityKey }, { artworkUrl(it.track) }, { it.track.title }, { it.track.artist.ifBlank { "Unknown artist" } }, authorizationHeader, onOpen = onListen, onDismiss = onDismissListening, progress = ::listeningFraction, square = true) }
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
    square: Boolean = false,
) {
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Text(title, style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.SemiBold)
        LazyRow(
            modifier = Modifier.focusRestorer().focusGroup(),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            items(values, key = itemKey) { value -> TvResumeCard(artwork(value), itemTitle(value), detail(value), authorizationHeader, progress(value), { onOpen(value) }, onDismiss?.let { dismiss -> { dismiss(value) } }, square) }
        }
    }
}

/** One focusable Home tile: opens on click, offers "Remove from Home" on long press and as an accessibility action. */
@Composable
private fun TvResumeFrame(title: String, onClick: () -> Unit, onDismiss: (() -> Unit)?, modifier: Modifier, shape: androidx.compose.ui.graphics.Shape, content: @Composable () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    var menuExpanded by remember { mutableStateOf(false) }
    androidx.compose.foundation.layout.Box {
        Card(
            modifier = modifier.onFocusChanged { focused = it.isFocused }
                .tvRemoteLongPress(onDismiss != null) { menuExpanded = true }
                .tvFocusVisual(focused, shape),
            shape = shape,
            colors = CardDefaults.cardColors(containerColor = if (focused) MaterialTheme.colorScheme.primaryContainer.copy(alpha = .62f) else MaterialTheme.colorScheme.surface),
        ) {
            androidx.compose.foundation.layout.Box(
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
            ) { content() }
        }
        if (onDismiss != null) TvContextDropdownMenu(expanded = menuExpanded, onDismissRequest = { menuExpanded = false }) {
            DropdownMenuItem(text = { Text("Remove from Home") }, modifier = Modifier.tvFocusBorder(), onClick = {
                menuExpanded = false
                onDismiss()
            })
        }
    }
}

@Composable
private fun TvResumeCard(artwork: String, title: String, detail: String, authorizationHeader: String?, progress: Float, onClick: () -> Unit, onDismiss: (() -> Unit)? = null, square: Boolean = false) {
    val width = if (square) 220.dp else 320.dp
    TvResumeFrame(title, onClick, onDismiss, Modifier.width(width), RoundedCornerShape(14.dp)) {
        Column {
            androidx.compose.foundation.layout.Box {
                AuthenticatedArtwork(artwork, authorizationHeader, title, Modifier.fillMaxWidth().aspectRatio(if (square) 1f else 16f / 9f))
                if (progress > 0f) LinearProgressIndicator(
                    progress = { progress.coerceIn(0f, 1f) },
                    modifier = Modifier.fillMaxWidth().height(5.dp).align(Alignment.BottomCenter),
                )
            }
            Column(Modifier.padding(horizontal = 12.dp, vertical = 10.dp), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                Text(title, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold, minLines = 2, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Text(detail, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}

/** The one thing to pick up first: big art, the title, how far along, and a Resume cue. */
@Composable
private fun TvHeroCard(label: String, artwork: String, title: String, detail: String, authorizationHeader: String?, progress: Float, onClick: () -> Unit, onDismiss: () -> Unit, modifier: Modifier = Modifier, square: Boolean = false) {
    TvResumeFrame(title, onClick, onDismiss, modifier.fillMaxWidth().height(190.dp), RoundedCornerShape(18.dp)) {
        Row(Modifier.fillMaxSize(), verticalAlignment = Alignment.CenterVertically) {
            androidx.compose.foundation.layout.Box(Modifier.fillMaxHeight().aspectRatio(if (square) 1f else 16f / 9f)) {
                AuthenticatedArtwork(artwork, authorizationHeader, title, Modifier.fillMaxSize(), cornerRadius = 0.dp)
                if (progress > 0f) LinearProgressIndicator(
                    progress = { progress.coerceIn(0f, 1f) },
                    modifier = Modifier.fillMaxWidth().height(6.dp).align(Alignment.BottomCenter),
                )
            }
            Column(Modifier.weight(1f).padding(horizontal = 28.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(label.uppercase(), style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.SemiBold)
                Text(title, style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Text(detail, style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                androidx.compose.material3.Surface(shape = androidx.compose.foundation.shape.CircleShape, color = MaterialTheme.colorScheme.primary, modifier = Modifier.padding(top = 6.dp)) {
                    Text(if (progress > 0f) "Resume · ${(progress * 100).toInt()}%" else "Play", Modifier.padding(horizontal = 22.dp, vertical = 8.dp), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onPrimary, fontWeight = FontWeight.SemiBold)
                }
            }
        }
    }
}

private fun listeningFraction(item: ContinueListening): Float =
    if (item.durationSeconds > 0) (item.positionSeconds / item.durationSeconds).toFloat().coerceIn(0f, 1f) else 0f

private fun videoContext(item: VideoItem): String = listOfNotNull(
    item.show.takeIf(String::isNotBlank),
    item.episode.takeIf { it > 0 }?.let { "S${item.season}E$it" },
).joinToString(" · ").ifBlank { "${(item.progressFraction * 100).toInt()}% watched" }
