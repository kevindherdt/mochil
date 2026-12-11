package net.kdhmedia.mochil.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import net.kdhmedia.mochil.ui.theme.MochilRadius
import net.kdhmedia.mochil.ui.theme.MochilSpace
import net.kdhmedia.mochil.ui.theme.MochilType
import net.kdhmedia.mochil.video.BrowseRowLoad
import net.kdhmedia.mochil.video.VideoBrowseShelf
import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoShow
import net.kdhmedia.mochil.video.browseRowKey

/*
 * The rows of the phone's poster page. Each is a heading with the catalog's name and "See all", over a strip of 2:3
 * posters with the title beneath; the page itself (switch, search, dialogs) is in PosterRowsBrowse.kt.
 *
 * Every card is one size and asks the server for one image size, so a row of twenty costs the same memory however
 * many rows have been scrolled past. Nothing here owns a pixel value: widths are sums of spacing tokens.
 */

/** 112dp: three and a bit posters across a 390dp phone, so the next one is visibly there to scroll to. */
private val POSTER_WIDTH: Dp = MochilSpace.s48 * 2 + MochilSpace.s16

/** 168dp: a 16:9 card as wide as one and a half posters, for the frame a person stopped at. */
private val CONTINUE_WIDTH: Dp = MochilSpace.s48 * 3 + MochilSpace.s24

private const val POSTER_PLACEHOLDERS = 5

/** A catalog's row: placeholders while it is out, posters when it landed, a retry if it failed, nothing if it is empty. */
@Composable
internal fun CatalogPosterRow(
    catalog: VideoCatalog,
    series: Boolean,
    load: BrowseRowLoad?,
    state: PosterRowsState,
    actions: PosterRowsActions,
) {
    // Only a row that is composed asks for its titles, and LazyColumn composes only what is near the viewport, so
    // this is the whole "load lazily" rule. Leaving drops a request that never got its turn.
    DisposableEffect(browseRowKey(catalog, series)) {
        actions.needRow(catalog, series)
        onDispose { actions.releaseRow(catalog, series) }
    }
    when (load) {
        null, BrowseRowLoad.Pending -> RowFrame(catalog.name, onSeeAll = null) { PosterPlaceholders() }
        is BrowseRowLoad.Ready -> PosterRow(load.shelf, state, actions)
        BrowseRowLoad.Failed -> RowFrame(catalog.name, onSeeAll = { actions.seeAll(catalog) }) {
            Row(Modifier.padding(horizontal = MochilSpace.s16), verticalAlignment = Alignment.CenterVertically) {
                Text("Could not load this row.", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                TextButton(onClick = { actions.needRow(catalog, series) }) { Text("Retry") }
            }
        }
        BrowseRowLoad.Empty -> Unit
    }
}

/** A row from a shelf already in hand: a catalog row that landed, or one catalog's group of search results. */
@Composable
internal fun PosterRow(shelf: VideoBrowseShelf, state: PosterRowsState, actions: PosterRowsActions) {
    RowFrame(shelf.catalog.name, onSeeAll = { actions.seeAll(shelf.catalog) }) {
        LazyRow(
            contentPadding = PaddingValues(horizontal = MochilSpace.s16),
            horizontalArrangement = Arrangement.spacedBy(MochilSpace.s12),
        ) {
            if (shelf.shows.isNotEmpty()) {
                items(shelf.shows, key = { it.sourceName }) { show -> ShowPoster(show, shelf.catalog, state, actions) }
            } else {
                items(shelf.items, key = { it.id }) { item ->
                    PosterCard(
                        title = item.displayTitle,
                        art = state.artwork(item.artworkPath),
                        auth = state.auth,
                        progress = item.progressFraction,
                        onClick = { actions.openItem(item) },
                    )
                }
            }
        }
    }
}

@Composable
private fun ShowPoster(show: VideoShow, catalog: VideoCatalog, state: PosterRowsState, actions: PosterRowsActions) {
    PosterCard(
        title = show.name,
        art = state.artwork(show.artworkPath),
        auth = state.auth,
        progress = 0f,
        onClick = { actions.openShow(catalog, show) },
    )
}

/** "Continue Playing": landscape cards with a progress line, because the frame someone stopped at is what they recognise. */
@Composable
internal fun ContinuePlayingRow(items: List<VideoItem>, state: PosterRowsState, actions: PosterRowsActions) {
    RowFrame(CONTINUE_PLAYING, onSeeAll = null) {
        LazyRow(
            contentPadding = PaddingValues(horizontal = MochilSpace.s16),
            horizontalArrangement = Arrangement.spacedBy(MochilSpace.s12),
        ) {
            items(items, key = { it.id }) { item ->
                val episode = item.show.isNotBlank()
                val still = if (episode || item.backdropPath.isBlank()) item.artworkPath else item.backdropPath
                val place = if (item.episode > 0) "S${item.season}E${item.episode}" else ""
                PosterCard(
                    title = item.show.ifBlank { item.displayTitle },
                    caption = if (episode) listOf(place, item.episodeTitle).filter(String::isNotBlank).joinToString(" · ") else "",
                    art = state.artwork(still),
                    auth = state.auth,
                    progress = item.progressFraction,
                    width = CONTINUE_WIDTH,
                    aspect = 16f / 9f,
                    clickLabel = "Resume",
                    onClick = { actions.playResume(item) },
                )
            }
        }
    }
}

/** The name of a row, with "See all" at its right end when the row has a grid behind it. */
@Composable
private fun RowFrame(name: String, onSeeAll: (() -> Unit)?, content: @Composable () -> Unit) {
    Column(Modifier.padding(bottom = MochilSpace.s16), verticalArrangement = Arrangement.spacedBy(MochilSpace.s4)) {
        Row(
            Modifier.fillMaxWidth().padding(start = MochilSpace.s16, end = MochilSpace.s8),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                name,
                modifier = Modifier.weight(1f).semantics { heading() },
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (onSeeAll != null) TextButton(onClick = onSeeAll) { Text(SEE_ALL) }
        }
        content()
    }
}

@Composable
private fun PosterPlaceholders() {
    Row(
        Modifier.padding(horizontal = MochilSpace.s16),
        horizontalArrangement = Arrangement.spacedBy(MochilSpace.s12),
    ) {
        repeat(POSTER_PLACEHOLDERS) {
            Box(Modifier.width(POSTER_WIDTH).aspectRatio(2f / 3f).clip(RoundedCornerShape(MochilRadius.r8)).shimmer())
        }
    }
}

/** One poster: artwork, a resume line over its foot when there is one, and the title beneath. */
@Composable
private fun PosterCard(
    title: String,
    art: String,
    auth: String?,
    progress: Float,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    width: Dp = POSTER_WIDTH,
    aspect: Float = 2f / 3f,
    caption: String = "",
    clickLabel: String = "Open",
) {
    Column(
        modifier.width(width).clickable(onClickLabel = "$clickLabel $title", role = Role.Button, onClick = onClick),
        verticalArrangement = Arrangement.spacedBy(MochilSpace.s4),
    ) {
        Box(
            Modifier.fillMaxWidth().aspectRatio(aspect)
                .clip(RoundedCornerShape(MochilRadius.r8))
                .background(MaterialTheme.colorScheme.surfaceVariant),
        ) {
            AuthenticatedArtwork(art, auth, title, Modifier.fillMaxSize())
            if (progress > 0f) ArtworkProgressScrim({ progress }, modifier = Modifier.align(Alignment.BottomCenter))
        }
        Text(
            tvCleanTitle(title),
            style = MochilType.cardTitle,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (caption.isNotBlank()) {
            Text(
                caption,
                style = MochilType.cardAuthor,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

private fun Modifier.fillMaxSize(): Modifier = this.fillMaxWidth().aspectRatio(1f).let { this }

internal const val CONTINUE_PLAYING = "Continue Playing"
internal const val SEE_ALL = "See all"
