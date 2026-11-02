package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items as rowItems
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ViewList
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.GridView
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.VerticalDivider
import androidx.activity.compose.BackHandler
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import net.kdhmedia.bobobooks.video.VideoItem
import net.kdhmedia.bobobooks.catalogue.catalogueItemIdentityKey
import net.kdhmedia.bobobooks.video.VideoLayout
import net.kdhmedia.bobobooks.video.VideoShow
import net.kdhmedia.bobobooks.video.VideoState

@Composable
fun VideoScreen(
    state: VideoState,
    artworkUrl: (String) -> String,
    authorizationHeader: String?,
    onOpenShow: (VideoShow) -> Unit,
    onCloseShow: () -> Unit,
    onSeason: (Int) -> Unit,
    onLayout: (VideoLayout) -> Unit,
    onSearchOpen: (Boolean) -> Unit,
    onSearch: (String) -> Unit,
    onPlay: (VideoItem) -> Unit,
    onDismissContinueWatching: (VideoItem) -> Unit,
    onSetWatched: (VideoItem, Boolean) -> Unit,
    onLoadMoreShows: () -> Unit,
    onLoadMoreItems: () -> Unit,
    onRetry: () -> Unit,
) {
    BoxWithConstraints(Modifier.fillMaxSize()) {
        if (usesMediaTwoPane(maxWidth.value.toInt(), state.selectedShow != null)) {
            BackHandler(onBack = onCloseShow)
            Row(Modifier.fillMaxSize()) {
                Column(Modifier.weight(.43f)) {
                    Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                        Text("Shows", Modifier.weight(1f), style = MaterialTheme.typography.titleLarge)
                        IconButton(onClick = { onLayout(if (state.layout == VideoLayout.Covers) VideoLayout.List else VideoLayout.Covers) }) {
                            Icon(if (state.layout == VideoLayout.Covers) Icons.AutoMirrored.Filled.ViewList else Icons.Default.GridView, if (state.layout == VideoLayout.Covers) "Use list view" else "Use cover view")
                        }
                    }
                    VideoRoot(state.copy(selectedShow = null, selectedSeason = null, items = emptyList(), continueWatching = emptyList(), loading = false, error = null), artworkUrl, authorizationHeader, onOpenShow, onPlay, onDismissContinueWatching, onSetWatched, onLoadMoreShows, onLoadMoreItems)
                }
                VerticalDivider()
                Box(Modifier.weight(.57f)) { VideoSinglePane(state, artworkUrl, authorizationHeader, onOpenShow, onCloseShow, onSeason, onLayout, onSearchOpen, onSearch, onPlay, onDismissContinueWatching, onSetWatched, onLoadMoreShows, onLoadMoreItems, onRetry) }
            }
        } else {
            VideoSinglePane(state, artworkUrl, authorizationHeader, onOpenShow, onCloseShow, onSeason, onLayout, onSearchOpen, onSearch, onPlay, onDismissContinueWatching, onSetWatched, onLoadMoreShows, onLoadMoreItems, onRetry)
        }
    }
}

@Composable
private fun VideoSinglePane(
    state: VideoState,
    artworkUrl: (String) -> String,
    authorizationHeader: String?,
    onOpenShow: (VideoShow) -> Unit,
    onCloseShow: () -> Unit,
    onSeason: (Int) -> Unit,
    onLayout: (VideoLayout) -> Unit,
    onSearchOpen: (Boolean) -> Unit,
    onSearch: (String) -> Unit,
    onPlay: (VideoItem) -> Unit,
    onDismissContinueWatching: (VideoItem) -> Unit,
    onSetWatched: (VideoItem, Boolean) -> Unit,
    onLoadMoreShows: () -> Unit,
    onLoadMoreItems: () -> Unit,
    onRetry: () -> Unit,
) {
    Column(Modifier.fillMaxSize()) {
        VideoToolbar(state, onLayout, onSearchOpen, onSearch)
        state.selectedShow?.let { show ->
            Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                IconButton(onClick = onCloseShow) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back to shows") }
                Text(show.name, Modifier.weight(1f), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            if (show.seasons.size > 1) LazyRow(Modifier.fillMaxWidth().padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                rowItems(show.seasons) { season -> FilterChip(selected = state.selectedSeason == season, onClick = { onSeason(season) }, label = { Text(if (season == 0) "Specials" else "Season $season") }) }
            }
        }
        when {
            state.loading -> AccessibleLoadingIndicator("Loading videos", Modifier.fillMaxSize())
            state.error != null -> Column(Modifier.fillMaxSize().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp, Alignment.CenterVertically)) {
                Text(state.error, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Button(onClick = onRetry) { Text("Try again") }
            }
            state.selectedShow == null && (state.shows.isNotEmpty() || state.items.isNotEmpty()) -> VideoRoot(state, artworkUrl, authorizationHeader, onOpenShow, onPlay, onDismissContinueWatching, onSetWatched, onLoadMoreShows, onLoadMoreItems)
            state.items.isEmpty() -> Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center) {
                Text("No videos found.", color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            else -> VideoItems(state, artworkUrl, authorizationHeader, onPlay, onSetWatched, onLoadMoreItems, onLoadMoreItems)
        }
    }
}

@Composable
private fun VideoToolbar(state: VideoState, onLayout: (VideoLayout) -> Unit, onSearchOpen: (Boolean) -> Unit, onSearch: (String) -> Unit) {
    HeaderActions {
        if (!state.searchOpen) IconButton(onClick = { onSearchOpen(true) }) { Icon(Icons.Default.Search, "Search videos") }
        IconButton(onClick = { onLayout(if (state.layout == VideoLayout.Covers) VideoLayout.List else VideoLayout.Covers) }) {
            Icon(if (state.layout == VideoLayout.Covers) Icons.AutoMirrored.Filled.ViewList else Icons.Default.GridView, if (state.layout == VideoLayout.Covers) "Use list view" else "Use cover view")
        }
    }
    if (state.searchOpen) OutlinedTextField(
        value = state.query,
        onValueChange = onSearch,
        modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp),
        singleLine = true,
        placeholder = { Text("Search this library") },
        trailingIcon = { IconButton(onClick = { onSearchOpen(false) }) { Icon(Icons.Default.Close, "Close search") } },
    )
}

@Composable
private fun VideoRoot(state: VideoState, artworkUrl: (String) -> String, authorizationHeader: String?, onOpen: (VideoShow) -> Unit, onPlay: (VideoItem) -> Unit, onDismissContinueWatching: (VideoItem) -> Unit, onSetWatched: (VideoItem, Boolean) -> Unit, onLoadMoreShows: () -> Unit, onLoadMoreItems: () -> Unit) {
    Column(Modifier.fillMaxSize()) {
        if (state.continueWatching.isNotEmpty() && state.query.isBlank()) ContinueWatching(state.continueWatching, artworkUrl, authorizationHeader, onPlay, onDismissContinueWatching)
        if (state.shows.isNotEmpty()) {
            if (state.layout == VideoLayout.Covers) VideoShowGrid(state, artworkUrl, authorizationHeader, onOpen, onLoadMoreShows, onLoadMoreShows, Modifier.weight(1f))
            else VideoShowList(state, artworkUrl, authorizationHeader, onOpen, onLoadMoreShows, onLoadMoreShows, Modifier.weight(1f))
        } else {
            VideoItems(state, artworkUrl, authorizationHeader, onPlay, onSetWatched, onLoadMoreItems, onLoadMoreItems, Modifier.weight(1f))
        }
    }
}

@Composable
private fun ContinueWatching(items: List<VideoItem>, artworkUrl: (String) -> String, authorizationHeader: String?, onPlay: (VideoItem) -> Unit, onDismiss: (VideoItem) -> Unit) {
    Column(Modifier.fillMaxWidth().padding(bottom = 14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text("Continue watching", Modifier.padding(horizontal = 16.dp), style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
        LazyRow(horizontalArrangement = Arrangement.spacedBy(10.dp), contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 16.dp)) {
            rowItems(items, key = { "continue:${it.libraryId}:${it.id}" }) { item ->
                var menuExpanded by remember(item.libraryId, item.id) { mutableStateOf(false) }
                Box {
                    Column(
                        Modifier.width(168.dp)
                            .combinedClickable(
                                onClickLabel = "Play ${item.displayTitle}",
                                onLongClickLabel = "More options",
                                role = Role.Button,
                                onClick = { onPlay(item) },
                                onLongClick = { menuExpanded = true },
                            )
                            .semantics {
                                customActions = listOf(CustomAccessibilityAction("Remove from Home") {
                                    onDismiss(item)
                                    true
                                })
                            },
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        AuthenticatedArtwork(artworkUrl(item.artworkPath), authorizationHeader, item.displayTitle, Modifier.fillMaxWidth().aspectRatio(16f / 9f))
                        ThinProgress({ item.progressFraction }, Modifier.fillMaxWidth().height(2.dp))
                        Text(item.displayTitle, style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                    DropdownMenu(expanded = menuExpanded, onDismissRequest = { menuExpanded = false }) {
                        DropdownMenuItem(text = { Text("Remove from Home") }, onClick = {
                            menuExpanded = false
                            onDismiss(item)
                        })
                    }
                }
            }
        }
    }
}

@Composable
private fun VideoShowGrid(state: VideoState, artworkUrl: (String) -> String, authorizationHeader: String?, onOpen: (VideoShow) -> Unit, onLoadMore: () -> Unit, onRetry: () -> Unit, modifier: Modifier = Modifier) {
    LazyVerticalGrid(GridCells.Adaptive(132.dp), modifier.fillMaxSize().padding(horizontal = 14.dp), horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(18.dp)) {
        items(state.shows, key = { it.sourceName }) { show ->
            VideoCard(
                art = { AuthenticatedArtwork(artworkUrl(show.artworkPath), authorizationHeader, show.name, it) }, aspect = 2f / 3f,
                title = show.name, caption = show.caption(),
                modifier = Modifier.gridCard().clickable(onClickLabel = "Open ${show.name}", role = Role.Button) { onOpen(show) }.padding(10.dp),
            )
        }
        videoPaging(state, onLoadMore, onRetry)
    }
}

@Composable
private fun VideoShowList(state: VideoState, artworkUrl: (String) -> String, authorizationHeader: String?, onOpen: (VideoShow) -> Unit, onLoadMore: () -> Unit, onRetry: () -> Unit, modifier: Modifier = Modifier) {
    LazyColumn(modifier.fillMaxSize()) {
        rowItems(state.shows, key = { it.sourceName }) { show ->
            val seasons = if (show.seasons.size == 1) "1 season" else "${show.seasons.size} seasons"
            val caption = show.caption().let { it.copy(text = "${it.text} · $seasons") }
            VideoListRow(
                art = { AuthenticatedArtwork(artworkUrl(show.artworkPath), authorizationHeader, show.name, Modifier.size(40.dp, 60.dp)) },
                artWidth = 40.dp, artHeight = 60.dp, title = show.name, caption = caption,
                modifier = Modifier.clickable(onClickLabel = "Open ${show.name}", role = Role.Button) { onOpen(show) },
            )
        }
        videoPaging(state, onLoadMore, onRetry)
    }
}

@Composable
private fun VideoItems(state: VideoState, artworkUrl: (String) -> String, authorizationHeader: String?, onPlay: (VideoItem) -> Unit, onSetWatched: (VideoItem, Boolean) -> Unit, onLoadMore: () -> Unit, onRetry: () -> Unit, modifier: Modifier = Modifier) {
    if (state.layout == VideoLayout.List) {
        VideoItemList(state, artworkUrl, authorizationHeader, onPlay, onSetWatched, onLoadMore, onRetry, modifier)
    } else {
        LazyVerticalGrid(GridCells.Adaptive(132.dp), modifier.fillMaxSize().padding(horizontal = 14.dp), horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(18.dp)) {
            items(state.items, key = { catalogueItemIdentityKey(it.libraryId, it.id) }) { item ->
                VideoItemActionSurface(item, onPlay, onSetWatched) { actionModifier ->
                    VideoCard(
                        art = { AuthenticatedArtwork(artworkUrl(item.artworkPath), authorizationHeader, item.displayTitle, it) },
                        aspect = if (item.episode > 0) 16f / 9f else 2f / 3f,
                        title = item.displayTitle, caption = item.caption(),
                        modifier = actionModifier.gridCard().padding(10.dp),
                    )
                }
            }
            videoPaging(state, onLoadMore, onRetry)
        }
    }
}

@Composable
private fun VideoItemList(state: VideoState, artworkUrl: (String) -> String, authorizationHeader: String?, onPlay: (VideoItem) -> Unit, onSetWatched: (VideoItem, Boolean) -> Unit, onLoadMore: () -> Unit, onRetry: () -> Unit, modifier: Modifier = Modifier) {
    LazyColumn(modifier.fillMaxSize()) {
        rowItems(state.items, key = { catalogueItemIdentityKey(it.libraryId, it.id) }) { item ->
            val episode = item.episode > 0
            val width = if (episode) 80.dp else 40.dp
            val height = if (episode) 45.dp else 60.dp
            val code = if (episode) "S${item.season.toString().padStart(2, '0')}E${item.episode.toString().padStart(2, '0')}" else null
            val caption = item.caption().let { c -> if (code == null) c else c.copy(text = listOf(code, c.text.removePrefix("Episode ${item.episode}").trim(' ', '·')).filter(String::isNotBlank).joinToString(" · ")) }
            VideoItemActionSurface(item, onPlay, onSetWatched) { actionModifier ->
                VideoListRow(
                    art = { AuthenticatedArtwork(artworkUrl(item.artworkPath), authorizationHeader, item.displayTitle, Modifier.size(width, height)) },
                    artWidth = width, artHeight = height, title = item.displayTitle, caption = caption, modifier = actionModifier,
                )
            }
        }
        videoPaging(state, onLoadMore, onRetry)
    }
}

private fun androidx.compose.foundation.lazy.grid.LazyGridScope.videoPaging(state: VideoState, onLoadMore: () -> Unit, onRetry: () -> Unit) {
    val error = state.pagingError
    if (error != null) item(key = "video-page-error", span = { androidx.compose.foundation.lazy.grid.GridItemSpan(maxLineSpan) }) {
        VideoPagingError(error, onRetry)
    } else if (state.nextOffset != null) item(key = "video-page-${state.nextOffset}", span = { androidx.compose.foundation.lazy.grid.GridItemSpan(maxLineSpan) }) {
        LaunchedEffect(state.nextOffset) { onLoadMore() }
        VideoPagingSpinner()
    }
}

private fun androidx.compose.foundation.lazy.LazyListScope.videoPaging(state: VideoState, onLoadMore: () -> Unit, onRetry: () -> Unit) {
    val error = state.pagingError
    if (error != null) item(key = "video-page-error") { VideoPagingError(error, onRetry) }
    else if (state.nextOffset != null) item(key = "video-page-${state.nextOffset}") {
        LaunchedEffect(state.nextOffset) { onLoadMore() }
        VideoPagingSpinner()
    }
}

@Composable
private fun VideoPagingSpinner() = AccessibleLoadingIndicator("Loading more videos", Modifier.fillMaxWidth().height(72.dp), size = 26.dp)

@Composable
private fun VideoPagingError(message: String, onRetry: () -> Unit) {
    Column(Modifier.fillMaxWidth().padding(16.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(message, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Button(onClick = onRetry) { Text("Retry") }
    }
}

@Composable
private fun VideoItemActionSurface(item: VideoItem, onPlay: (VideoItem) -> Unit, onSetWatched: (VideoItem, Boolean) -> Unit, content: @Composable (Modifier) -> Unit) {
    var menuExpanded by remember(item.libraryId, item.id) { mutableStateOf(false) }
    Box {
        content(
            Modifier.combinedClickable(
                onClickLabel = if (item.playable) "Play ${item.displayTitle}" else null,
                onLongClickLabel = "Video options",
                role = Role.Button,
                onClick = { if (item.playable) onPlay(item) },
                onLongClick = { menuExpanded = true },
            ).semantics {
                customActions = listOf(CustomAccessibilityAction(if (item.finished) "Mark as unwatched" else "Mark as watched") {
                    onSetWatched(item, !item.finished)
                    true
                })
            },
        )
        DropdownMenu(expanded = menuExpanded, onDismissRequest = { menuExpanded = false }) {
            DropdownMenuItem(
                text = { Text(if (item.finished) "Mark as unwatched" else "Mark as watched") },
                onClick = { menuExpanded = false; onSetWatched(item, !item.finished) },
            )
        }
    }
}
