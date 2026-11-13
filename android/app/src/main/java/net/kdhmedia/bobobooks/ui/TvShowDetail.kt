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
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.outlined.CheckCircle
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
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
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

/**
 * What the header can afford on the window it actually has, measured rather than guessed: the show
 * title is measured with the real type scale, the story slot takes the largest line count that still
 * leaves the pills and the episode rail inside the band, and the year line is the first thing dropped
 * when even one line of story will not fit. A TV can report anything from 400dp to 720dp and the
 * viewer can raise the system font scale, so a fixed rule cannot hold: get this wrong and Compose
 * scrolls the header under the top bar the moment an episode takes focus, which is exactly what the
 * real set showed twice.
 */
internal data class TvShowHeaderLayout(val storyLines: Int, val factsVisible: Boolean)

internal fun tvShowHeaderLayout(
    windowWidth: Dp,
    windowHeight: Dp,
    titleHeight: Dp,
    factsHeight: Dp,
    storyLineHeight: Dp,
    pillsHeight: Dp,
    railHeight: Dp,
): TvShowHeaderLayout {
    val band = windowHeight - TvPageTopInset - TvPageBottomInset - 4.dp
    val fixed = titleHeight + factsHeight + TvPageGap * 3 + 6.dp * 2 + pillsHeight + railHeight * TvEpisodeRailFocusGrowth + 6.dp
    val storyLines = ((band - fixed) / storyLineHeight).toInt().coerceIn(1, 3)
    val fits = fixed + storyLineHeight * storyLines <= band
    return TvShowHeaderLayout(storyLines, factsVisible = fits)
}

private val TvPageTopInset = 64.dp
private val TvPageBottomInset = 20.dp
private val TvPageGap = 10.dp
private val TvPillsHeight = 48.dp

/** Landscape episode card at 16:9, the tallest block the header has to leave room for. */
private val TvEpisodeRailHeight = 230.dp * 9 / 16

/** A focused card grows by 6% and carries a halo; the reveal scroll must fit that, not the flat card. */
private val TvEpisodeRailFocusGrowth = 1.07f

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
    BoxWithConstraints(modifier.fillMaxSize()) {
        val density = LocalDensity.current
        val headerStyle = MaterialTheme.typography.headlineSmall
        val bodyStyle = tvDetailStoryStyle(MaterialTheme.typography.bodyMedium)
        val factsStyle = MaterialTheme.typography.bodyMedium
        val measurer = rememberTextMeasurer()
        val headerTitle = tvCleanTitle(show.name)
        // Measure what this window can afford instead of assuming one: the title wraps differently at
        // every width, and a raised system font scale changes every block the header shares the band with.
        val headerLayout = remember(headerTitle, maxWidth, maxHeight, headerStyle, bodyStyle, density) {
            val titleHeight = with(density) {
                measurer.measure(
                    AnnotatedString(headerTitle), headerStyle, maxLines = 2, overflow = TextOverflow.Ellipsis,
                    constraints = Constraints(maxWidth = (((maxWidth - 56.dp) * 0.5f) - 8.dp).roundToPx()),
                ).size.height.toDp()
            }
            with(density) {
                tvShowHeaderLayout(
                    windowWidth = maxWidth,
                    windowHeight = maxHeight,
                    titleHeight = titleHeight,
                    factsHeight = factsStyle.lineHeight.toDp() + 9.dp,
                    storyLineHeight = bodyStyle.lineHeight.toDp(),
                    pillsHeight = TvPillsHeight * density.fontScale,
                    railHeight = TvEpisodeRailHeight,
                )
            }
        }
        // The bottom inset is 20dp, not the 96dp the movie page still carries: nothing is drawn under
        // this screen, and the old inset was what pushed the title and story under the top bar once
        // the rail took focus. With it the header, story, pills and rail all fit, so focusing an
        // episode no longer scrolls them away and the cast row simply sits below the fold.
        Column(Modifier.fillMaxSize().padding(start = 12.dp, end = 44.dp, top = 64.dp, bottom = 20.dp).verticalScroll(pageScroll).focusRestorer().focusGroup(), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Column(Modifier.fillMaxWidth(.5f).padding(start = 8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(headerTitle, style = headerStyle, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                val facts = details?.let { tvFactsLine(show.year, it) }.orEmpty().ifBlank { tvShowMeta(show) }
                if (headerLayout.factsVisible && facts.isNotBlank()) {
                    if (details != null && tvFactsLine(show.year, details).isNotBlank()) TvTitleFacts(facts, details)
                    else Text(facts, style = factsStyle, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                Text(focusedEpisode?.overview?.takeIf(String::isNotBlank) ?: show.overview, style = bodyStyle, color = MaterialTheme.colorScheme.onSurfaceVariant, minLines = headerLayout.storyLines, maxLines = headerLayout.storyLines, overflow = TextOverflow.Ellipsis)
            }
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
            // The rail owns the full width. The focused episode's synopsis lives above, beside the
            // title, instead of in a second column that repeated it and ran off the right edge.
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
                    Box(Modifier.width(230.dp)) {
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
            // The cast row is a second section, not a tail on the rail. The gap puts it clearly past
            // the bottom edge - no sliver of the heading - so the header and rail own the screen and
            // Down brings the cast up.
            Box(Modifier.height(56.dp))
            VideoCastRow(details, artwork, auth)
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
private fun TvCompactPill(label: String, onClick: () -> Unit, modifier: Modifier = Modifier, play: Boolean = false, selected: Boolean = false) {
    var focused by remember { mutableStateOf(false) }
    Box(
        // 48dp stays the remote target; only the visible pill inside it shrinks.
        modifier.heightIn(min = 48.dp).widthIn(min = 48.dp).onFocusChanged { focused = it.isFocused }
            .combinedClickable(interactionSource = remember { MutableInteractionSource() }, indication = null, role = if (play) Role.Button else Role.Tab, onClick = onClick),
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
    // Same dead inset as the show page had, and no way to reach the cast row once it spilled past the
    // bottom edge; the page scrolls now, so a focused control or actor is always brought into view.
    BoxWithConstraints(modifier.fillMaxSize().padding(start = 20.dp, end = 44.dp, top = 64.dp, bottom = 20.dp)) {
        val wide = maxWidth >= 700.dp
        val showPoster = wide && maxHeight >= 300.dp && art.isNotBlank()
        val density = LocalDensity.current
        val titleStyle = MaterialTheme.typography.headlineMedium
        val storyStyle = tvDetailStoryStyle(MaterialTheme.typography.bodyMedium)
        val factsStyle = MaterialTheme.typography.bodyMedium
        val measurer = rememberTextMeasurer()
        val columnWidth = if (wide) (maxWidth - 56.dp) * .65f else maxWidth - 64.dp
        // Same rule as the show page: the title, the story and the buttons have to share the band, so
        // measure the title and give the story what is left instead of a fixed five lines.
        val overviewLines = remember(item.id, maxHeight, columnWidth, titleStyle, storyStyle, density) {
            val titleHeight = with(density) {
                measurer.measure(
                    AnnotatedString(tvCleanTitle(item.displayTitle)), titleStyle, maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    constraints = Constraints(maxWidth = columnWidth.roundToPx()),
                ).size.height.toDp()
            }
            val line = with(density) { storyStyle.lineHeight.toDp() }
            val facts = with(density) { factsStyle.lineHeight.toDp() } + 8.dp
            val progress = if (item.progressFraction > 0f && !item.finished) 13.dp else 0.dp
            val controls = 96.dp
            val available = maxHeight - TvPageTopInset - TvPageBottomInset - titleHeight - facts - progress - 8.dp * 3 - 16.dp - controls
            (available / line).toInt().coerceIn(1, 4)
        }
        Row(Modifier.fillMaxSize().verticalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(28.dp), verticalAlignment = Alignment.Top) {
            // Keep the hero readable on compact windows; the backdrop still supplies artwork there.
            if (showPoster) {
                AuthenticatedArtwork(art, auth, tvCleanTitle(item.displayTitle), Modifier.width(170.dp).aspectRatio(2f / 3f), cornerRadius = 10.dp)
            }
            Column(Modifier.fillMaxWidth(if (wide) .65f else 1f), verticalArrangement = Arrangement.spacedBy(16.dp)) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(tvCleanTitle(item.displayTitle), style = titleStyle, fontWeight = FontWeight.Bold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    if (details != null && tvFactsLine(item.year, details).isNotBlank()) TvTitleFacts(tvFactsLine(item.year, details), details)
                    else tvMovieMeta(item).takeIf(String::isNotBlank)?.let { Text(it, style = factsStyle, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                    if (item.overview.isNotBlank()) Text(item.overview, style = storyStyle, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = overviewLines, overflow = TextOverflow.Ellipsis)
                            if (item.progressFraction > 0f && !item.finished) TvProgressBar(item.progressFraction, Modifier.width(280.dp), 5.dp)
                }
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                    TvPlayPill(
                        label = if (item.resumeSeconds > 0 && !item.finished) "Resume" else "Play",
                        onClick = onPlay,
                        modifier = Modifier.then(LocalTvContentFocus.current?.let { Modifier.focusRequester(it) } ?: Modifier),
                    )
                    TvRoundButton(
                        icon = if (item.finished) Icons.Default.CheckCircle else Icons.Outlined.CheckCircle,
                        label = if (item.finished) "Mark unwatched" else "Mark watched",
                        active = item.finished,
                        onClick = { onSetWatched(!item.finished) },
                    )
                }
                Box(Modifier.height(40.dp))
                VideoCastRow(details, artwork, auth)
            }
        }
    }
}

/** A round icon button with its action written underneath; the ring and lift show where the remote is. */
@Composable
internal fun TvRoundButton(icon: androidx.compose.ui.graphics.vector.ImageVector, label: String, active: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier) {
    var focused by remember { mutableStateOf(false) }
    Column(
        modifier.onFocusChanged { focused = it.isFocused }
            .combinedClickable(interactionSource = remember { MutableInteractionSource() }, indication = null, role = Role.Button, onClick = onClick),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Box(
            Modifier.size(48.dp).tvFocusVisual(focused, CircleShape, focusedScale = 1.08f)
                .background(if (active) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surface, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, null, Modifier.size(26.dp), tint = if (active) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurface)
        }
        Text(label, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
    }
}
