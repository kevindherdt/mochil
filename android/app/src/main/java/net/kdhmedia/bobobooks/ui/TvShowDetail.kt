package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.flow.distinctUntilChanged
import net.kdhmedia.bobobooks.video.VideoItem
import net.kdhmedia.bobobooks.video.VideoShow
import net.kdhmedia.bobobooks.video.VideoState

/** What the big button on a show should do: pick up the first unfinished episode, else start from the top. */
internal fun tvShowPlayTarget(items: List<VideoItem>): VideoItem? =
    items.firstOrNull { !it.finished && it.resumeSeconds > 0 }
        ?: items.firstOrNull { !it.finished }
        ?: items.firstOrNull()

internal fun tvShowMeta(show: VideoShow): String = listOfNotNull(
    show.year.takeIf { it > 0 }?.toString(),
    "${show.seasons.size} ${if (show.seasons.size == 1) "season" else "seasons"}",
    "${show.count} ${if (show.count == 1) "episode" else "episodes"}",
    show.watchLabel.takeIf { show.watchedCount > 0 || show.inProgressCount > 0 },
).joinToString(" · ")

internal fun tvEpisodeLabel(item: VideoItem): String = listOfNotNull(
    item.episode.takeIf { it > 0 }?.let { "S${item.season} · E$it" },
    item.durationSeconds.takeIf { it > 0 }?.let { "${(it / 60).toInt().coerceAtLeast(1)} min" },
).joinToString(" · ")

/** A show opened on TV: its art and story at the top, a Play button, the seasons, then the episodes in order. */
@Composable
internal fun TvShowDetail(
    show: VideoShow,
    state: VideoState,
    auth: String?,
    artwork: (String) -> String,
    onSeason: (Int) -> Unit,
    onPlay: (VideoItem) -> Unit,
    onSetWatched: (VideoItem, Boolean) -> Unit,
    onMore: () -> Unit,
    onFocus: (TvFocusDetail) -> Unit,
    modifier: Modifier = Modifier,
) {
    val listState = rememberLazyListState()
    val target = tvShowPlayTarget(state.items)
    LaunchedEffect(listState, state.nextOffset, state.loadingMore) {
        if (state.nextOffset == null || state.loadingMore) return@LaunchedEffect
        snapshotFlow { listState.layoutInfo.let { it.totalItemsCount to (it.visibleItemsInfo.lastOrNull()?.index ?: -1) } }
            .distinctUntilChanged()
            .collect { (total, last) -> if (last >= total - 3) onMore() }
    }
    LazyColumn(
        modifier.fillMaxSize().focusRestorer().focusGroup(),
        state = listState,
        contentPadding = PaddingValues(start = 12.dp, end = 44.dp, top = 8.dp, bottom = 96.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item(key = "header") {
            Row(Modifier.fillMaxWidth().height(210.dp).padding(bottom = 6.dp), horizontalArrangement = Arrangement.spacedBy(24.dp)) {
                AuthenticatedArtwork(artwork(show.artworkPath), auth, show.name, Modifier.fillMaxHeight().aspectRatio(2f / 3f), cornerRadius = 14.dp)
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(show.name, style = MaterialTheme.typography.headlineLarge, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Text(tvShowMeta(show), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (show.overview.isNotBlank()) Text(show.overview, style = MaterialTheme.typography.bodyLarge, maxLines = 3, overflow = TextOverflow.Ellipsis)
                    Box(Modifier.weight(1f))
                    target?.let { next ->
                        TvPlayPill(
                            label = if (next.resumeSeconds > 0) "Resume · S${next.season}E${next.episode}" else if (state.items.any { it.finished }) "Next · S${next.season}E${next.episode}" else "Play",
                            onClick = { onPlay(next) },
                            modifier = Modifier.then(LocalTvContentFocus.current?.let { Modifier.focusRequester(it) } ?: Modifier),
                        )
                    }
                }
            }
        }
        if (show.seasons.size > 1) item(key = "seasons") {
            LazyRow(Modifier.focusRestorer().focusGroup(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                items(show.seasons, key = { it }) { season ->
                    TvPill("Season $season", selected = state.selectedSeason == season, onClick = { onSeason(season) })
                }
            }
        }
        items(state.items, key = VideoItem::id, contentType = { "tv-episode" }) { episode ->
            TvEpisodeRow(episode, auth, artwork(episode.artworkPath), onPlay = { onPlay(episode) }, onSetWatched = { onSetWatched(episode, it) }) {
                onFocus(TvFocusDetail(episode.displayTitle, tvEpisodeLabel(episode)))
            }
        }
    }
}

@Composable
internal fun TvPlayPill(label: String, onClick: () -> Unit, modifier: Modifier = Modifier) {
    var focused by remember { mutableStateOf(false) }
    Row(
        modifier.height(48.dp)
            .onFocusChanged { focused = it.isFocused }
            .tvFocusVisual(focused, CircleShape, focusedScale = 1.06f)
            .background(MaterialTheme.colorScheme.primary, CircleShape)
            .combinedClickable(interactionSource = remember { MutableInteractionSource() }, indication = null, role = Role.Button, onClick = onClick)
            .padding(horizontal = 22.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(Icons.Default.PlayArrow, null, Modifier.size(26.dp), tint = MaterialTheme.colorScheme.onPrimary)
        Text(label, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.onPrimary, maxLines = 1)
    }
}

/** A choice chip: filled when it is the current one, outlined by the focus ring when the remote is on it. */
@Composable
internal fun TvPill(label: String, selected: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier) {
    var focused by remember { mutableStateOf(false) }
    val shape = CircleShape
    Box(
        modifier.height(40.dp)
            .onFocusChanged { focused = it.isFocused }
            .tvFocusVisual(focused, shape, focusedScale = 1.05f)
            .background(if (selected) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surface, shape)
            .combinedClickable(interactionSource = remember { MutableInteractionSource() }, indication = null, role = Role.Tab, onClick = onClick)
            .padding(horizontal = 20.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(label, style = MaterialTheme.typography.titleSmall, fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium, color = if (selected) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurface, maxLines = 1)
    }
}

@Composable
private fun TvEpisodeRow(
    item: VideoItem,
    auth: String?,
    art: String,
    onPlay: () -> Unit,
    onSetWatched: (Boolean) -> Unit,
    onFocused: () -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    var menu by remember(item.id) { mutableStateOf(false) }
    val shape = RoundedCornerShape(14.dp)
    Box {
        Row(
            Modifier.fillMaxWidth().height(96.dp)
                .onFocusChanged { focused = it.isFocused; if (it.isFocused) onFocused() }
                .tvRemoteLongPress { menu = true }
                .tvFocusVisual(focused, shape, focusedScale = 1.02f)
                .background(if (focused) MaterialTheme.colorScheme.primaryContainer.copy(alpha = .62f) else MaterialTheme.colorScheme.surface, shape)
                .combinedClickable(interactionSource = remember { MutableInteractionSource() }, indication = null, role = Role.Button, onClick = onPlay, onLongClick = { menu = true }),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(Modifier.fillMaxHeight().aspectRatio(16f / 9f)) {
                AuthenticatedArtwork(art, auth, item.displayTitle, Modifier.fillMaxSize(), cornerRadius = 14.dp)
                if (item.progressFraction > 0f || item.finished) LinearProgressIndicator(
                    progress = { if (item.finished) 1f else item.progressFraction },
                    modifier = Modifier.fillMaxWidth().height(4.dp).align(Alignment.BottomCenter),
                )
            }
            Column(Modifier.weight(1f).padding(horizontal = 18.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(item.displayTitle, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Text(tvEpisodeLabel(item), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
            }
            if (item.finished) Icon(Icons.Default.CheckCircle, "Watched", Modifier.padding(end = 18.dp).size(28.dp), tint = MaterialTheme.colorScheme.primary)
        }
        TvContextDropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
            DropdownMenuItem(
                text = { Text(if (item.finished) "Mark as unwatched" else "Mark as watched") },
                onClick = { menu = false; onSetWatched(!item.finished) },
                modifier = Modifier.tvFocusBorder(),
            )
        }
    }
}

internal fun tvMovieMeta(item: VideoItem): String = listOfNotNull(
    item.year.takeIf { it > 0 }?.toString(),
    item.durationSeconds.takeIf { it > 0 }?.let { seconds ->
        val minutes = (seconds / 60).toInt().coerceAtLeast(1)
        if (minutes >= 60) "${minutes / 60} h ${minutes % 60} min" else "$minutes min"
    },
    "Watched".takeIf { item.finished },
).joinToString(" · ")

/** A movie opened on TV: its poster and story with Play (or Resume) and a watched toggle, before anything starts. */
@Composable
internal fun TvMovieDetail(
    item: VideoItem,
    auth: String?,
    art: String,
    onPlay: () -> Unit,
    onSetWatched: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    Row(modifier.fillMaxSize().padding(start = 12.dp, end = 44.dp, top = 8.dp, bottom = 96.dp), horizontalArrangement = Arrangement.spacedBy(32.dp)) {
        AuthenticatedArtwork(art, auth, item.displayTitle, Modifier.fillMaxHeight().aspectRatio(2f / 3f), cornerRadius = 16.dp)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(item.displayTitle, style = MaterialTheme.typography.headlineLarge, fontWeight = FontWeight.SemiBold, maxLines = 3, overflow = TextOverflow.Ellipsis)
            tvMovieMeta(item).takeIf(String::isNotBlank)?.let { Text(it, style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurfaceVariant) }
            if (item.overview.isNotBlank()) Text(item.overview, style = MaterialTheme.typography.bodyLarge, maxLines = 6, overflow = TextOverflow.Ellipsis)
            if (item.progressFraction > 0f && !item.finished) LinearProgressIndicator(progress = { item.progressFraction }, modifier = Modifier.width(320.dp).height(5.dp))
            Box(Modifier.weight(1f))
            Row(horizontalArrangement = Arrangement.spacedBy(14.dp), verticalAlignment = Alignment.CenterVertically) {
                TvPlayPill(
                    label = if (item.resumeSeconds > 0 && !item.finished) "Resume" else "Play",
                    onClick = onPlay,
                    modifier = Modifier.then(LocalTvContentFocus.current?.let { Modifier.focusRequester(it) } ?: Modifier),
                )
                TvPill(if (item.finished) "Mark unwatched" else "Mark watched", selected = false, onClick = { onSetWatched(!item.finished) })
            }
        }
    }
}
