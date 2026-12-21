package net.kdhmedia.mochil.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.shape.RoundedCornerShape
import kotlinx.coroutines.launch
import net.kdhmedia.mochil.video.VideoBrowseShelf
import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoShow
import net.kdhmedia.mochil.video.VideoState

/**
 * A Jellyfin server opened on the television: one choice at the top (Movies or Series) and, under it, "Continue
 * Playing" when something is part-way through, then a row per catalog of that kind — "Popular", "Recently Added", "Netflix" — each a shelf of posters.
 *
 * The shape is the one a streaming service uses because it answers "what is on this server" before it asks "which of
 * eighteen lists do you want": the screen this replaced was a heading, nine chips, another heading and the same nine
 * chips, with the lower half of the page empty and not a single poster until a chip was pressed. Nothing here decides
 * what a catalog holds or how it pages — a row is that catalog's first page, and "See all" hands the catalog to the
 * grid the whole app already uses.
 *
 * The server's name stays at the top, so two connections never look alike, and a tab with nothing under it is not
 * offered at all — one view does not get to advertise a Series page it cannot fill.
 */
@Composable
internal fun TvJellyfinBrowse(
    title: String,
    movies: Boolean,
    seriesAvailable: Boolean,
    series: Boolean,
    onSeries: (Boolean) -> Unit,
    catalogs: List<VideoCatalog>,
    filters: List<VideoCatalog>,
    resume: List<VideoItem> = emptyList(),
    video: VideoState,
    actions: TvVideoActions,
    auth: String?,
    artwork: (String) -> String,
    onOpenCatalog: (VideoCatalog) -> Unit,
    onOpenShow: (VideoCatalog, VideoShow) -> Unit,
    onCloseShow: () -> Unit,
    rows: TvBrowseRows = TvBrowseRows(),
    connectionId: String = title,
) {
    var openMovie by remember(connectionId) { mutableStateOf<VideoItem?>(null) }
    var filtersOpen by remember(connectionId) { mutableStateOf(false) }
    var editing by remember(connectionId) { mutableStateOf(false) }
    var searching by remember(connectionId) { mutableStateOf(false) }
    val openShow = video.selectedShow
    // Which card opened the page that is now on screen. Back has to put focus back on it, and the card it was on is
    // gone from the composition while the detail page is up, so the requester is remembered here and attached by key.
    var returnTo by remember(connectionId) { mutableStateOf<String?>(null) }
    val returnFocus = remember(connectionId) { FocusRequester() }
    // TvLibraryScreen provides LocalTvContentFocus for the library grid and the page it opens. This route is not under
    // it, so the local is null here and the opened title had nothing to ask for focus: the ring fell through to the
    // navigation rail, which widens for its labels and reflowed the title the viewer had just opened. Own the
    // requester when nobody above provides one, and hand it to the page.
    val inheritedContentFocus = LocalTvContentFocus.current
    val ownContentFocus = remember(connectionId) { FocusRequester() }
    val contentFocus = inheritedContentFocus ?: ownContentFocus
    var wasOpen by remember(connectionId) { mutableStateOf(false) }

    LaunchedEffect(openMovie?.id, openShow?.sourceName) {
        if (openMovie != null || openShow != null || wasOpen) contentFocus.requestFocusSoon()
        wasOpen = openMovie != null || openShow != null
    }
    // The rows are back: put the ring on the card that was opened, not on the first card of the page. The card left the
    // composition while the detail page was up, so its focus node is a frame or two younger than this effect.
    LaunchedEffect(openMovie, openShow, returnTo) {
        if (openMovie == null && openShow == null && returnTo != null) {
            repeat(4) {
                if (runCatching { returnFocus.requestFocus() }.isSuccess) return@LaunchedEffect
                withFrameNanos { }
            }
            returnTo = null
        }
    }

    // A detail page is a screen, not a layer over the grid: while one is up the rows leave the composition, so their
    // posters cannot show through it, and the title's backdrop gets the whole frame instead of the page's flat fill.
    // The list state stays here so coming back lands on the same place, and the loader drops only rows still in flight.
    val detailOpen = openMovie != null || openShow != null
    val listState = remember(connectionId) { LazyListState() }
    // One scroll position per shelf survives the detail page leaving composition, so the poster that opened it is
    // composed again on return and can take focus back.
    val shelfStates = remember(connectionId) { mutableMapOf<String, LazyListState>() }
    fun shelfState(catalog: VideoCatalog): LazyListState =
        shelfStates.getOrPut(catalog.libraryId) { LazyListState() }

    Box(
        Modifier.fillMaxSize().background(
            if (detailOpen) Color.Transparent else MaterialTheme.colorScheme.background,
        ),
    ) {
        if (!detailOpen) LazyColumn(
            state = listState,
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = TV_BROWSE_INSET, top = 20.dp, end = 12.dp, bottom = 36.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp),
        ) {
            item(key = "header") {
                // The server's name and the choice share one line: a second line for two tabs costs a shelf's worth of
                // posters on a 540dp screen, and the page exists to show posters.
                Row(
                    modifier = Modifier.fillMaxWidth().padding(start = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(20.dp),
                ) {
                    Text(
                        title,
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    // Two tabs, and only when the server keeps something under both. A single tab is a dead control.
                    if (movies && seriesAvailable) {
                        TvPill(label = TV_BROWSE_MOVIES, selected = !series, onClick = { onSeries(false) })
                        TvPill(label = TV_BROWSE_SERIES, selected = series, onClick = { onSeries(true) })
                    }
                    if (filters.isNotEmpty()) TvPill(label = TV_BROWSE_FILTERS, selected = false, onClick = { filtersOpen = true })
                    TvPill(label = TV_BROWSE_SEARCH, selected = searching, onClick = { searching = !searching; if (!searching) rows.onSearch("") })
                    TvPill(label = TV_BROWSE_ROWS, selected = false, onClick = { editing = true })
                }
            }
            if (searching) item(key = "search") { TvBrowseSearchField(rows.search.query, rows.onSearch) }
            if (catalogs.isEmpty() && filters.isEmpty()) {
                item(key = "empty") {
                    Text(
                        TV_BROWSE_EMPTY,
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(start = 8.dp, top = 24.dp),
                    )
                }
            }
            val found = searching && rows.search.query.trim().length >= 2
            if (found) {
                tvBrowseSearchItems(rows.search) { shelf -> TvBrowseShelf(shelf, auth, artwork, returnTo, returnFocus, { onOpenCatalog(shelf.catalog) }, { item ->
                    if (item.folder) {
                        onOpenCatalog(shelf.catalog)
                        actions.openCollection(item)
                    } else {
                        returnTo = item.id
                        openMovie = item
                    }
                }, { show -> returnTo = show.sourceName; onOpenShow(shelf.catalog, show) }, state = shelfState(shelf.catalog)) }
            } else {
                if (resume.isNotEmpty()) {
                    item(key = "continue") { TvContinueShelf(resume, auth, artwork, onPlay = actions.play) }
                }
                items(catalogs, key = { it.libraryId }) { catalog ->
                    TvLazyShelf(catalog, series, rows) { shelf ->
                        TvBrowseShelf(
                            shelf = shelf,
                            auth = auth,
                            artwork = artwork,
                            returnKey = returnTo,
                            returnFocus = returnFocus,
                            onSeeAll = { onOpenCatalog(shelf.catalog) },
                            onOpenItem = { item ->
                                if (item.folder) {
                                    onOpenCatalog(shelf.catalog)
                                    actions.openCollection(item)
                                } else {
                                    returnTo = item.id
                                    openMovie = item
                                }
                            },
                            onOpenShow = { show -> returnTo = show.sourceName; onOpenShow(shelf.catalog, show) },
                            state = shelfState(shelf.catalog),
                        )
                    }
                }
            }
        }

        if (editing) {
            EditRowsDialog(rows.editable, rows.settings, onToggle = rows.onToggle, onMove = rows.onMove, onDismiss = { editing = false })
        }

        if (filtersOpen) {
            AlertDialog(
                onDismissRequest = { filtersOpen = false },
                title = { Text(TV_BROWSE_FILTERS) },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        filters.forEach { filter ->
                            TvPill(label = filter.name, selected = false, onClick = { filtersOpen = false; onOpenCatalog(filter) })
                        }
                    }
                },
                confirmButton = {},
            )
        }

        val movie = openMovie
        // The page reads LocalTvContentFocus to know which control takes the ring when it opens; provide it so both the
        // movie page and the show page here get the same requester the request above uses.
        androidx.compose.runtime.CompositionLocalProvider(LocalTvContentFocus provides contentFocus) {
        when {
            movie != null -> {
                BackHandler { openMovie = null }
                TvMovieDetail(
                    movie,
                    auth,
                    artwork(movie.artworkPath),
                    movie.backdropPath.takeIf(String::isNotBlank)?.let(artwork).orEmpty(),
                    { actions.play(movie) },
                    { watched ->
                        actions.setWatched(movie, watched)
                        // The shelf rows are not reloaded by setWatched, so keep the open detail's snapshot in step:
                        // otherwise its label and progress bar stay on the old watched state and the next press repeats it.
                        openMovie = movie.copy(finished = watched, resumeSeconds = if (watched) 0.0 else movie.resumeSeconds)
                    },
                    details = video.details["item:${movie.id}"],
                    onDetails = { actions.loadDetails(null, movie) },
                    artwork = artwork,
                    onVersions = { actions.versions(movie) }.takeIf { video.versionsAvailable },
                )
            }
            openShow != null -> {
                BackHandler(onBack = onCloseShow)
                TvShowDetail(
                    openShow,
                    video,
                    auth,
                    artwork,
                    onSeason = actions.selectSeason,
                    onPlay = actions.play,
                    onSetWatched = actions.setWatched,
                    onMore = actions.loadMore,
                    onFocus = {},
                    onDetails = actions.loadDetails,
                    onVersions = actions.versions,
                )
            }
        }
        }
    }
}

/**
 * One catalog as a titled shelf: the catalog's name, a "See all" at the row's right end and its first page of posters.
 *
 * "See all" sits at the far end of the heading line, not beside the name: the rows of a page then share one right-hand
 * column, so going up and down between "Popular" and "Trending" keeps the ring in the same two places — the name above,
 * and at the end of the line the way through to the whole catalog. Beside the name it moved with every title's length,
 * and a row of twenty posters has no end on screen to hang it off instead.
 */
@Composable
internal fun TvBrowseShelf(
    shelf: VideoBrowseShelf,
    auth: String?,
    artwork: (String) -> String,
    returnKey: String?,
    returnFocus: FocusRequester,
    onSeeAll: () -> Unit,
    onOpenItem: (VideoItem) -> Unit,
    onOpenShow: (VideoShow) -> Unit,
    state: LazyListState = rememberLazyListState(),
) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(
            // Full width, so the pill ends against the same right edge every row uses (the poster row's 24dp inset)
            // instead of trailing each catalog name by a different amount.
            modifier = Modifier.fillMaxWidth().padding(start = 8.dp, end = 24.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text(
                shelf.catalog.name,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                // Fills the line, so "See all" lands against the page's right edge whatever the catalog is called.
                modifier = Modifier.weight(1f),
            )
            TvPill(label = TV_BROWSE_SEE_ALL, selected = false, onClick = onSeeAll)
        }
        LazyRow(
            state = state,
            modifier = Modifier.fillMaxWidth(),
            contentPadding = PaddingValues(start = 8.dp, end = 24.dp, top = 4.dp, bottom = 4.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            if (shelf.shows.isNotEmpty()) {
                items(shelf.shows, key = { it.sourceName }) { show ->
                    TvBrowsePoster(
                        title = tvCleanTitle(show.name),
                        art = artwork(show.artworkPath),
                        auth = auth,
                        progress = 0f,
                        modifier = if (show.sourceName == returnKey) Modifier.focusRequester(returnFocus) else Modifier,
                        onClick = { onOpenShow(show) },
                    )
                }
            } else {
                items(shelf.items, key = { it.id }) { item ->
                    TvBrowsePoster(
                        title = tvCleanTitle(item.displayTitle),
                        art = artwork(item.artworkPath),
                        auth = auth,
                        progress = item.progressFraction,
                        modifier = if (item.id == returnKey) Modifier.focusRequester(returnFocus) else Modifier,
                        onClick = { onOpenItem(item) },
                    )
                }
            }
        }
    }
}

/**
 * What the owner is part-way through, as the page's first row: landscape cards with a progress bar, because a person
 * resuming something recognises the frame they stopped at faster than a poster. Pressing a card plays it from where it
 * left off — this row is a shortcut back into a title, so it skips the detail page the other rows open.
 *
 * A film draws its backdrop when the listing has one and its poster otherwise; an episode draws its still. An episode is captioned with its place in the series, which its own title alone does not say.
 */
@Composable
private fun TvContinueShelf(
    items: List<VideoItem>,
    auth: String?,
    artwork: (String) -> String,
    onPlay: (VideoItem) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(
            TV_BROWSE_CONTINUE,
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
            modifier = Modifier.padding(start = 8.dp),
        )
        LazyRow(
            modifier = Modifier.fillMaxWidth(),
            contentPadding = PaddingValues(start = 8.dp, end = 24.dp, top = 4.dp, bottom = 4.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            items(items, key = { it.id }) { item ->
                val episode = item.show.isNotBlank()
                val still = if (episode || item.backdropPath.isBlank()) item.artworkPath else item.backdropPath
                val place = if (item.episode > 0) "S${item.season}E${item.episode}" else ""
                TvBrowsePoster(
                    title = tvCleanTitle(item.show.ifBlank { item.displayTitle }),
                    art = artwork(still),
                    auth = auth,
                    progress = item.progressFraction,
                    width = TV_CONTINUE_CARD_WIDTH,
                    aspect = 16f / 9f,
                    caption = if (episode) listOf(place, item.episodeTitle).filter(String::isNotBlank).joinToString(" · ") else "",
                    onClick = { onPlay(item) },
                )
            }
        }
    }
}

/** One poster on a browse row: 2:3 artwork with its title beneath, because a poster is not legible from a couch. */
@Composable
private fun TvBrowsePoster(
    title: String,
    art: String,
    auth: String?,
    progress: Float,
    modifier: Modifier = Modifier,
    width: Dp = TV_BROWSE_POSTER_WIDTH,
    aspect: Float = 2f / 3f,
    caption: String = "",
    onClick: () -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    // A poster grows 6% when focused and the ring is drawn outside it, so ask for the grown frame or the ring gets
    // clipped by the row's edge on the first and last card.
    val tile = remember { BringIntoViewRequester() }
    val scope = rememberCoroutineScope()
    var tileSize by remember { mutableStateOf(IntSize.Zero) }
    val ring = with(LocalDensity.current) { 8.dp.toPx() }
    Column(
        modifier = modifier.width(width),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Card(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(aspect)
                .bringIntoViewRequester(tile)
                .onSizeChanged { tileSize = it }
                .onFocusChanged { state ->
                    focused = state.isFocused
                    val size = tileSize
                    if (state.isFocused && size != IntSize.Zero) scope.launch {
                        tile.bringIntoView(Rect(-ring, -ring, size.width + ring, size.height + ring))
                    }
                }
                .tvFocusVisual(focused, TV_BROWSE_POSTER_SHAPE),
            shape = TV_BROWSE_POSTER_SHAPE,
            colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        ) {
            Box(
                Modifier.fillMaxSize().combinedClickable(
                    onClickLabel = "Open $title",
                    role = Role.Button,
                    onClick = onClick,
                ),
            ) {
                AuthenticatedArtwork(art, auth, title, Modifier.fillMaxSize(), cornerRadius = 0.dp)
                if (progress > 0f) TvProgressBar(progress, Modifier.fillMaxWidth().align(Alignment.BottomCenter), 4.dp)
            }
        }
        Text(
            title,
            style = MaterialTheme.typography.bodySmall,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            textAlign = TextAlign.Start,
            modifier = Modifier.padding(horizontal = 2.dp),
        )
        if (caption.isNotBlank()) {
            Text(
                caption,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(horizontal = 2.dp),
            )
        }
    }
}

/**
 * The row inset of a browse page. Deliberately the narrow margin the film and show pages use, not a centred column:
 * posters run to the right edge so the row continues off screen, which is what says "there is more that way".
 */
private val TV_BROWSE_INSET = 20.dp

/** 96dp of poster is six across a 960dp television at this gap, the density the shelves were measured at. */
internal val TV_BROWSE_POSTER_WIDTH = 96.dp

/** A 16:9 card this wide is 95dp tall: the shelf and the first catalog row both fit a 540dp screen. */
private val TV_CONTINUE_CARD_WIDTH = 168.dp

private val TV_BROWSE_POSTER_SHAPE = RoundedCornerShape(8.dp)

internal const val TV_BROWSE_MOVIES = "Movies"
internal const val TV_BROWSE_SERIES = "Series"
internal const val TV_BROWSE_FILTERS = "Filters"
internal const val TV_BROWSE_CONTINUE = "Continue Playing"
internal const val TV_BROWSE_SEARCH = "Search"
internal const val TV_BROWSE_ROWS = "Rows"
internal const val TV_BROWSE_SEE_ALL = "See all"
internal const val TV_BROWSE_EMPTY = "This server has no libraries"
