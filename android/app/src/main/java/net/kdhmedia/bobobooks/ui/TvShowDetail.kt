package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.flow.distinctUntilChanged
import net.kdhmedia.bobobooks.video.VideoItem
import net.kdhmedia.bobobooks.video.VideoShow
import net.kdhmedia.bobobooks.video.VideoState
import net.kdhmedia.bobobooks.video.VideoTitleDetails

/** What the big button on a show should do: pick up the first unfinished episode, else start from the top. */
internal fun tvShowPlayTarget(items: List<VideoItem>): VideoItem? =
    items.firstOrNull { !it.finished && it.resumeSeconds > 0 }
        ?: items.firstOrNull { !it.finished }
        ?: items.firstOrNull()

internal fun tvShowMeta(show: VideoShow): String = listOfNotNull(
    show.year.takeIf { it > 0 }?.toString(),
    tvCount(show.seasons.size, "season"),
    tvCount(show.count, "episode"),
).joinToString(" · ")

internal fun tvEpisodeLabel(item: VideoItem): String = listOfNotNull(
    item.episode.takeIf { it > 0 }?.let { "S${item.season} · E$it" },
    item.durationSeconds.takeIf { it > 0 }?.let { "${(it / 60).toInt().coerceAtLeast(1)} min" },
).joinToString(" · ")

/** The synopsis is supporting text: a step under bodyMedium, which is sized for a book page. */
internal fun tvDetailStoryStyle(base: TextStyle) = base.copy(fontSize = 16.sp, lineHeight = 21.sp)

/** A show opened on TV: its backdrop behind a compact title, story and Play button, the seasons, then a rail of episodes. */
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
    onDetails: (VideoShow?, VideoItem?) -> Unit = { _, _ -> },
    modifier: Modifier = Modifier,
) {
    LaunchedEffect(show.sourceName) { onDetails(show, null) }
    val details = state.details["show:${show.sourceName}"]
    var focusedEpisodeId by remember(show.sourceName, state.selectedSeason) { mutableStateOf<String?>(null) }
    val focusedEpisode = state.items.firstOrNull { it.id == focusedEpisodeId }
    val railState = rememberLazyListState()
    val pageScroll = rememberScrollState()
    // The cast row sits below the rail, so focusing it scrolls the page down; coming back up left the
    // title and story above the fold, and the focused episode's synopsis with them. The offset is read
    // when focus LEAVES the rail, before that scroll starts, and restored on the way back in.
    var railOffset by remember { mutableStateOf<Int?>(null) }
    LaunchedEffect(focusedEpisodeId) {
        if (focusedEpisodeId != null) railOffset?.let { pageScroll.animateScrollTo(it) }
    }
    val target = tvShowPlayTarget(state.items)
    TvBackdropEffect(show.backdropPath.takeIf(String::isNotBlank)?.let(artwork) ?: artwork(show.artworkPath))
    LaunchedEffect(railState, state.nextOffset, state.loadingMore) {
        if (state.nextOffset == null || state.loadingMore) return@LaunchedEffect
        snapshotFlow { railState.layoutInfo.let { it.totalItemsCount to (it.visibleItemsInfo.lastOrNull()?.index ?: -1) } }
            .distinctUntilChanged()
            .collect { (total, last) -> if (last >= total - 3) onMore() }
    }
    BoxWithConstraints(modifier.fillMaxSize().padding(start = 20.dp, end = 44.dp, top = 64.dp, bottom = 20.dp)) {
        val viewportHeight = maxHeight
        Column(Modifier.fillMaxSize().verticalScroll(pageScroll).focusRestorer().focusGroup()) {
            TvDetailPage(viewportHeight, hero = {
                TvDetailHero(
                    title = tvCleanTitle(show.name),
                    story = focusedEpisode?.overview?.takeIf(String::isNotBlank) ?: show.overview,
                    modifier = Modifier.fillMaxWidth(),
                    headerFraction = .65f,
                    facts = {
                        val facts = details?.let { tvFactsLine(show.year, it) }.orEmpty().ifBlank { tvShowMeta(show) }
                        TvTitleFacts(facts, details)
                    },
                    controls = {
                        Row(Modifier.padding(start = 8.dp), horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
                            target?.let { next ->
                                TvPlayPill(
                                    label = if (next.resumeSeconds > 0) "Resume · S${next.season}E${next.episode}" else if (state.items.any { it.finished }) "Next · S${next.season}E${next.episode}" else "Play",
                                    onClick = { onPlay(next) },
                                    modifier = Modifier.then(LocalTvContentFocus.current?.let { Modifier.focusRequester(it) } ?: Modifier),
                                    compact = true,
                                )
                            }
                            if (show.seasons.size > 1) show.seasons.forEach { season ->
                                TvPill("Season $season", selected = state.selectedSeason == season, onClick = { onSeason(season) }, compact = true)
                            }
                        }
                    },
                    rail = {
                        BoxWithConstraints {
                            val cardWidth = minOf(230.dp, (maxHeight - 12.dp).coerceAtLeast(0.dp) * 16 / 9)
                            LazyRow(
                                Modifier.fillMaxWidth().onFocusChanged {
                                    if (!it.hasFocus) {
                                        // Read before the cast row's reveal scroll starts, so the restore lands on the
                                        // position the header and rail were laid out at.
                                        if (focusedEpisodeId != null) railOffset = pageScroll.value
                                        focusedEpisodeId = null
                                    }
                                }.focusRestorer().focusGroup(),
                                state = railState,
                                contentPadding = PaddingValues(start = 8.dp, end = 24.dp, top = 6.dp, bottom = 6.dp),
                                horizontalArrangement = Arrangement.spacedBy(14.dp),
                            ) {
                                items(state.items, key = VideoItem::id, contentType = { "tv-episode" }) { episode ->
                                    var menu by remember(episode.id) { mutableStateOf(false) }
                                    Box(Modifier.width(cardWidth)) {
                                        TvMediaCard(
                                            tvCleanTitle(episode.displayTitle), tvEpisodeLabel(episode), artwork(episode.artworkPath), auth, TvArtworkRatio.Landscape,
                                            { onPlay(episode) },
                                            progress = episode.progressFraction, completed = episode.finished,
                                            onLongClick = { menu = true },
                                        ) { focusedEpisodeId = episode.id; onFocus(TvFocusDetail(episode.displayTitle, tvEpisodeLabel(episode))) }
                                        TvContextDropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                                            DropdownMenuItem(
                                                text = { Text(if (episode.finished) "Mark as unwatched" else "Mark as watched") },
                                                onClick = { menu = false; onSetWatched(episode, !episode.finished) },
                                                modifier = Modifier.tvFocusBorder(),
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    },
                )
            }, cast = { VideoCastRow(details, artwork, auth) })
        }
    }
}

@Composable
internal fun TvPlayPill(label: String, onClick: () -> Unit, modifier: Modifier = Modifier, compact: Boolean = false) {
    if (compact) {
        TvCompactPill(label, onClick, modifier, play = true)
        return
    }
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
internal fun TvPill(label: String, selected: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier, compact: Boolean = false) {
    if (compact) {
        TvCompactPill(label, onClick, modifier, selected = selected)
        return
    }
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
private fun TvCompactPill(label: String, onClick: () -> Unit, modifier: Modifier = Modifier, play: Boolean = false, selected: Boolean = false, tab: Boolean = true) {
    var focused by remember { mutableStateOf(false) }
    Box(
        // 48dp stays the remote target; only the visible pill inside it shrinks.
        modifier.heightIn(min = 48.dp).widthIn(min = 48.dp).onFocusChanged { focused = it.isFocused }
            .combinedClickable(interactionSource = remember { MutableInteractionSource() }, indication = null, role = if (play || !tab) Role.Button else Role.Tab, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Row(
            Modifier.testTag("compact-$label").tvFocusVisual(focused, CircleShape, focusedScale = 1.05f)
                .background(if (play) MaterialTheme.colorScheme.primary else if (selected) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surface, CircleShape)
                .heightIn(min = 32.dp).padding(horizontal = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp),
        ) {
            if (play) Icon(Icons.Default.PlayArrow, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onPrimary)
            Text(label, style = MaterialTheme.typography.titleSmall.copy(fontSize = 16.sp), fontWeight = FontWeight.SemiBold,
                color = if (play) MaterialTheme.colorScheme.onPrimary else if (selected) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurface,
                maxLines = 1)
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

/** A movie opened on TV: its backdrop behind a compact title and story, with Play (or Resume) and a watched toggle. */
@Composable
internal fun TvMovieDetail(
    item: VideoItem,
    auth: String?,
    art: String,
    backdrop: String,
    onPlay: () -> Unit,
    onSetWatched: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
    details: VideoTitleDetails? = null,
    onDetails: () -> Unit = {},
    artwork: (String) -> String = { it },
) {
    LaunchedEffect(item.id) { onDetails() }
    TvBackdropEffect(backdrop.ifBlank { art })
    val pageScroll = rememberScrollState()
    var controlsFocused by remember { mutableStateOf(false) }
    LaunchedEffect(controlsFocused) { if (controlsFocused) pageScroll.animateScrollTo(0) }
    BoxWithConstraints(modifier.fillMaxSize().padding(start = 20.dp, end = 44.dp, top = 64.dp, bottom = 20.dp)) {
        val viewportHeight = maxHeight
        val showPoster = maxWidth >= 700.dp && maxHeight >= 300.dp && art.isNotBlank()
        Column(Modifier.fillMaxSize().verticalScroll(pageScroll)) {
            TvDetailPage(viewportHeight, hero = {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(28.dp)) {
                    if (showPoster) AuthenticatedArtwork(art, auth, tvCleanTitle(item.displayTitle), Modifier.width(170.dp).aspectRatio(2f / 3f), cornerRadius = 10.dp)
                    TvDetailHero(
                        title = tvCleanTitle(item.displayTitle),
                        story = item.overview,
                        modifier = Modifier.weight(1f),
                        facts = { TvTitleFacts(tvFactsLine(item.year, details).ifBlank { tvMovieMeta(item) }, details) },
                        controls = {
                            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                if (item.progressFraction > 0f && !item.finished) TvProgressBar(item.progressFraction, Modifier.width(280.dp), 5.dp)
                                Row(Modifier.onFocusChanged { controlsFocused = it.hasFocus }, horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                                    TvPlayPill(
                                        label = if (item.resumeSeconds > 0 && !item.finished) "Resume" else "Play",
                                        onClick = onPlay,
                                        modifier = Modifier.then(LocalTvContentFocus.current?.let { Modifier.focusRequester(it) } ?: Modifier),
                                        compact = true,
                                    )
                                    TvCompactPill(
                                        label = if (item.finished) "Mark unwatched" else "Mark watched",
                                        selected = item.finished,
                                        tab = false,
                                        onClick = { onSetWatched(!item.finished) },
                                    )
                                }
                            }
                        },
                    )
                }
            }, cast = { VideoCastRow(details, artwork, auth) })
        }
    }
}
