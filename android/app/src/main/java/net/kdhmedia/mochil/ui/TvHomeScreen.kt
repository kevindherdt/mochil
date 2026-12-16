package net.kdhmedia.mochil.ui

import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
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
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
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
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.layout.onSizeChanged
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
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import net.kdhmedia.mochil.audio.AudioTrack
import net.kdhmedia.mochil.audio.identityKey
import net.kdhmedia.mochil.catalogue.BookSummary
import net.kdhmedia.mochil.catalogue.LibrarySummary
import net.kdhmedia.mochil.catalogue.catalogueItemIdentityKey
import net.kdhmedia.mochil.dashboard.ContinueListening
import net.kdhmedia.mochil.dashboard.DashboardState
import kotlinx.coroutines.launch
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoShelf
import net.kdhmedia.mochil.ui.theme.heroTitle
import net.kdhmedia.mochil.ui.theme.SectionLabelTracking
import net.kdhmedia.mochil.ui.theme.sectionLabel

@Composable
internal fun TvHomeScreen(
    state: DashboardState,
    artworkUrl: (AudioTrack) -> String,
    videoArtworkUrl: (VideoItem) -> String,
    videoBackdropUrl: (VideoItem) -> String = { "" },
    authorizationHeader: String?,
    onListen: (ContinueListening) -> Unit,
    onWatch: (VideoItem) -> Unit,
    onDismissListening: (ContinueListening) -> Unit,
    onDismissWatching: (VideoItem) -> Unit,
    onRetry: () -> Unit,
    focusRail: () -> Unit,
    shelves: List<VideoShelf> = emptyList(),
) {
    val retryFocus = remember { FocusRequester() }
    val firstFocus = remember { FocusRequester() }
    val empty = state.listening.isEmpty() && state.watching.isEmpty() && shelves.isEmpty()
    // Open on the first thing to resume; with nothing to resume (or a failed load) the rail is the place to be.
    LaunchedEffect(state.error, state.loading, empty) {
        when {
            state.loading && empty -> Unit
            state.error != null -> runCatching { retryFocus.requestFocus() }
            empty -> focusRail()
            else -> firstFocus.requestFocusSoon()
        }
    }
    val firstWatching = state.watching.firstOrNull()
    val firstListening = state.listening.firstOrNull()
    val initial = when {
        firstWatching != null -> TvHomeFocus("Continue watching", tvCleanTitle(firstWatching.displayTitle), videoContext(firstWatching), videoArtworkUrl(firstWatching), firstWatching.progressFraction, firstWatching.overview, videoBackdropUrl(firstWatching))
        firstListening != null -> TvHomeFocus("Continue listening", firstListening.track.title, firstListening.track.artist.ifBlank { "Unknown artist" }, artworkUrl(firstListening.track), listeningFraction(firstListening))
        else -> null
    }
    // The focused item is held here but never *read* here: every focus move used to invalidate this whole screen, which
    // recomposed both rails and restarted the 400ms backdrop crossfade for a poster that had usually not changed. The two
    // children below read it instead, so only they recompose.
    val focus = remember { mutableStateOf<TvHomeFocus?>(null) }
    val background = MaterialTheme.colorScheme.background
    Box(Modifier.fillMaxSize()) {
        // The thing under the remote becomes the screen backdrop, so Home always looks like what you are about to watch.
        TvHomeBackdrop(focus, initial)
        Column(Modifier.fillMaxSize().padding(start = 4.dp, end = 16.dp, top = 12.dp)) {
            TvHomeHeader(focus, initial)
            LazyColumn(
                Modifier.weight(1f).focusRestorer().focusGroup(),
                contentPadding = PaddingValues(bottom = 32.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (state.error != null) {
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
                }
                if (state.loading && empty) {
                    item { AccessibleLoadingIndicator("Loading Home", Modifier.fillMaxWidth().height(180.dp)) }
                } else if (empty) {
                    if (state.error == null) item { Text("Start something on Mochil and it will appear here.", style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                } else {
                    if (state.watching.isNotEmpty()) item(key = "watching") {
                        TvSection("Continue watching", state.watching, { catalogueItemIdentityKey(it.libraryId, it.id) }, authorizationHeader, onWatch, onDismissWatching, firstFocus = firstFocus.takeIf { firstWatching != null },
                            art = { videoArtworkUrl(it) }, name = { tvCleanTitle(it.displayTitle) }, detail = { videoContext(it) }, progress = VideoItem::progressFraction,
                            onFocused = { focus.value = TvHomeFocus("Continue watching", tvCleanTitle(it.displayTitle), videoContext(it), videoArtworkUrl(it), it.progressFraction, it.overview, videoBackdropUrl(it)) })
                    }
                    // One row per video library. Without these Home was two resume rails over an empty backdrop,
                    // so the only way to see what the catalogue held was to leave Home for the rail.
                    shelves.forEachIndexed { index, shelf ->
                        item(key = "shelf-${shelf.libraryId}") {
                            TvSection(shelf.title, shelf.items, { catalogueItemIdentityKey(it.libraryId, it.id) }, authorizationHeader, onWatch, null,
                                // With no resume rails the first shelf is the only thing a viewer may open Home on.
                                firstFocus = firstFocus.takeIf { index == 0 && firstWatching == null && state.listening.isEmpty() },
                                art = { videoArtworkUrl(it) }, name = { tvShelfName(it) }, detail = { tvShelfDetail(it) }, progress = VideoItem::progressFraction,
                                onFocused = { focus.value = TvHomeFocus(shelf.title, tvShelfName(it), tvShelfDetail(it), videoArtworkUrl(it), it.progressFraction, it.overview, videoBackdropUrl(it)) })
                        }
                    }
                    // Audio comes last: a full listening row costs 145dp and pushes the first library row off a
                    // 540dp TV, and video is what this screen is for.
                    if (state.listening.isNotEmpty()) item(key = "listening") {
                        TvSection("Continue listening", state.listening, { it.track.identityKey }, authorizationHeader, onListen, onDismissListening, firstFocus = firstFocus.takeIf { firstWatching == null },
                            art = { artworkUrl(it.track) }, name = { it.track.title }, detail = { it.track.artist.ifBlank { "Unknown artist" } }, progress = ::listeningFraction, square = true,
                            onFocused = { focus.value = TvHomeFocus("Continue listening", it.track.title, it.track.artist.ifBlank { "Unknown artist" }, artworkUrl(it.track), listeningFraction(it)) })
                    }
                }
            }
        }
    }
}

/**
 * The billboard above the rails. Its own composable on purpose: it is the one part of Home that changes on every focus
 * move, and reading the focused item here keeps that change from recomposing the two rails beneath it.
 */
@Composable
private fun TvHomeHeader(focus: androidx.compose.runtime.MutableState<TvHomeFocus?>, initial: TvHomeFocus?) {
    val shown = focus.value ?: initial
    // Text over art, not a page. Measured on a 960x540 box: the old header ran a 37.5dp title and a 21dp line with
    // 20dp of air above it, so the whole billboard block sat 47% down the screen before the first rail. The sheet's
    // numbers are 28dp title, 12dp metadata, a two-line 12dp synopsis, inside the top third.
    // The block is a fixed four rows whether or not this item has a second title line, a metadata line and a synopsis.
    // The rails sit under it, so a title that needed two lines pushed every row 64dp down for one D-pad step and pulled
    // them back on the next: the cards appeared to bob while the remote moved sideways along a row. Reserving the
    // tallest case costs the short titles some air and keeps the rows still, which is the trade a ten-foot UI wants.
    // Nothing focused and nothing to resume: no block at all, so a fresh library keeps its empty state where the sheet
    // put it. Once there is content the block below is a fixed size whatever item the D-pad lands on.
    if (shown != null) {
        // No eyebrow. The billboard names the item the rail under it carries, and that rail already has its own
        // small-caps header: printing "CONTINUE WATCHING" above the title and again five dp below it was the same
        // words twice on a 540dp screen, for 16dp the next row wanted.
        // Every state of the block is four rows: a blank line still occupies a line, and the progress track's space is
        // held by a spacer when the item has none, so the block is the same height for every item.
        Column(Modifier.fillMaxWidth(.7f).padding(start = 8.dp, bottom = 6.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(shown.title, style = heroTitle, fontWeight = FontWeight.SemiBold, minLines = 2, maxLines = 2, overflow = TextOverflow.Ellipsis)
            val fraction = shown.progress.takeIf { it >= .01f }
                ?.let { "${(it * 100).toInt()}% ${if (shown.label == "Continue listening") "listened" else "watched"}" }
                .orEmpty()
            val line = listOf(shown.detail, fraction).filter(String::isNotBlank).joinToString(" · ")
            // 12dp at label weight: the sheet's number, and the same size as the synopsis so the block under the title
            // reads as one note rather than a heading with a caption.
            Text(line.ifBlank { " " }, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
            // Two lines of story is what tells one unfamiliar cover from another; a synopsis that would need a third
            // line is the detail page's job, so this stops at two and ellipsises instead of pushing the rails down.
            Text(shown.overview.ifBlank { " " }, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, minLines = 2, maxLines = 2, overflow = TextOverflow.Ellipsis)
            // A billboard without its progress is just a poster: how far in you are is the reason to resume. The space it
            // takes is held either way, so an item without progress does not shorten the block.
            if (shown.progress >= .01f) TvProgressBar(shown.progress, Modifier.widthIn(max = 220.dp).fillMaxWidth(.45f).padding(top = 2.dp), height = 4.dp) else Spacer(Modifier.height(6.dp))
        }
    }
}

/** The backdrop, reading the focused item in its own scope so a D-pad step does not recompose the rails. */
@Composable
private fun TvHomeBackdrop(focus: androidx.compose.runtime.MutableState<TvHomeFocus?>, initial: TvHomeFocus?) {
    val shown = focus.value ?: initial
    TvBackdropEffect(shown?.let { it.backdrop.ifBlank { it.art } }.orEmpty(), fallback = shown?.art.orEmpty())
}

private data class TvHomeFocus(val label: String, val title: String, val detail: String, val art: String, val progress: Float, val overview: String = "", val backdrop: String = "")

@Composable
private fun <T> TvSection(
    title: String,
    values: List<T>,
    itemKey: (T) -> Any,
    authorizationHeader: String?,
    onOpen: (T) -> Unit,
    onDismiss: ((T) -> Unit)?,
    firstFocus: FocusRequester?,
    art: (T) -> String,
    name: (T) -> String,
    detail: (T) -> String,
    progress: (T) -> Float,
    onFocused: (T) -> Unit,
    square: Boolean = false,
) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(sectionLabel(title), style = MaterialTheme.typography.labelLarge.copy(letterSpacing = SectionLabelTracking), fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(start = 8.dp))
        LazyRow(Modifier.focusRestorer().focusGroup(), contentPadding = PaddingValues(start = 8.dp, end = 12.dp, top = 2.dp, bottom = 2.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            itemsIndexed(values, key = { _, value -> itemKey(value) }) { index, value ->
                val tileTitle = name(value)
                // Focus scrolling asks for the focused frame only, so on a short window at a large text size the tile's
                // title stayed below the fold and its ring lost the room it grows into. Ask for the whole tile instead.
                val tile = remember { BringIntoViewRequester() }
                val scope = rememberCoroutineScope()
                var tileSize by remember { mutableStateOf(IntSize.Zero) }
                val ring = with(LocalDensity.current) { 8.dp.toPx() }
                // Same card as the library shelves: the art on its own, the title and detail beneath it.
                Column(
                    Modifier.width(if (square) 96.dp else 112.dp).bringIntoViewRequester(tile).onSizeChanged { tileSize = it },
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    TvResumeFrame(
                        tileTitle, { onOpen(value) }, onDismiss?.let { dismiss -> { dismiss(value) } },
                        Modifier.fillMaxWidth().aspectRatio(if (square) 1f else 16f / 9f).then(if (index == 0 && firstFocus != null) Modifier.focusRequester(firstFocus) else Modifier),
                        RoundedCornerShape(10.dp),
                        onFocused = {
                            onFocused(value)
                            val size = tileSize
                            if (size != IntSize.Zero) scope.launch {
                                tile.bringIntoView(Rect(-ring, -ring, size.width + ring, size.height + ring))
                            }
                        },
                    ) {
                        Box(Modifier.fillMaxSize()) {
                            AuthenticatedArtwork(art(value), authorizationHeader, tileTitle, Modifier.fillMaxSize(), cornerRadius = 0.dp)
                            if (progress(value) > 0f) TvProgressBar(progress(value), Modifier.fillMaxWidth().align(Alignment.BottomCenter), 4.dp)
                        }
                    }
                    Column(Modifier.padding(horizontal = 4.dp)) {
                        // 13dp, one line, on a 112dp card: the sheet's number. It replaced a 21dp title that ellipsised
                        // after three words; a caption under a still is a label, not a headline.
                        Text(tileTitle, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Text(detail(value).ifBlank { " " }, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                }
            }
        }
    }
}

/** One focusable Home tile: opens on click, offers "Remove from Home" on long press and as an accessibility action. */
@Composable
private fun TvResumeFrame(title: String, onClick: () -> Unit, onDismiss: (() -> Unit)?, modifier: Modifier, shape: androidx.compose.ui.graphics.Shape, onFocused: () -> Unit = {}, content: @Composable () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    var menuExpanded by remember { mutableStateOf(false) }
    androidx.compose.foundation.layout.Box {
        Card(
            modifier = modifier.onFocusChanged { focused = it.isFocused; if (it.isFocused) onFocused() }
                .tvRemoteLongPress(onDismiss != null) { menuExpanded = true }
                .tvFocusVisual(focused, shape),
            shape = shape,
            colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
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

private fun listeningFraction(item: ContinueListening): Float =
    if (item.durationSeconds > 0) (item.positionSeconds / item.durationSeconds).toFloat().coerceIn(0f, 1f) else 0f

private fun videoContext(item: VideoItem): String = listOfNotNull(
    item.show.takeIf(String::isNotBlank)?.let(::tvCleanTitle),
    item.episode.takeIf { it > 0 }?.let { "S${item.season}E$it" },
).joinToString(" · ")

/** A shelf card leads with the series when the item is an episode, and without the trailing year: 132dp fits about
 * eighteen characters, so "Baki Hanma (2021)" spent a quarter of the caption on a number nobody reads in a row. */
private fun tvShelfName(item: VideoItem): String =
    tvCleanTitle(item.show.ifBlank { item.displayTitle }).replace(TRAILING_YEAR, "")

private val TRAILING_YEAR = Regex("\\s*\\((?:19|20)\\d{2}\\)\\s*$")

/** The line under a shelf card: the season/episode marker, then the episode's own title when it has one. */
private fun tvShelfDetail(item: VideoItem): String = if (item.show.isBlank()) {
    videoContext(item)
} else {
    listOfNotNull(
        item.episode.takeIf { it > 0 }?.let { "S${item.season}E$it" },
        item.episodeTitle.takeIf(String::isNotBlank),
    ).joinToString(" · ")
}
