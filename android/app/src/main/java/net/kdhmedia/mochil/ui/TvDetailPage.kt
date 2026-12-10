package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/**
 * How much of the Cast section must stay on screen at the fold when the whole section cannot: its heading and the top
 * of the portraits, so the page reads as continued rather than as having no cast.
 */
internal val TvCastPeek = 52.dp

/** Below this the hero cannot hold its mandatory title and controls, so squeezing it to fit the cast would overlap them. */
private val TvHeroFloor = 150.dp

/**
 * Cast sits directly under the hero. The hero is measured against the room left once the whole Cast section is
 * reserved, so title, facts, synopsis and cast share one viewport (it trims synopsis lines first, as it does for the
 * episode rail). When even that leaves the hero no room for its mandatory blocks, Cast still starts under the hero and
 * the hero is held to leave [TvCastPeek] visible at the fold: the page scrolls on to the rest of the section, but the
 * heading and the top of the portraits are never relocated below the viewport.
 * All decisions use measured children, including real text and the parent's dock inset.
 */
@Composable
internal fun TvDetailPage(
    viewportHeight: Dp,
    hero: @Composable () -> Unit,
    cast: @Composable () -> Unit,
) {
    Layout(content = { Box { hero() }; Box { cast() } }) { children, constraints ->
        val viewport = viewportHeight.roundToPx()
        val loose = constraints.copy(minWidth = 0, minHeight = 0)
        val actors = children[1].measure(loose)
        val gap = if (actors.height > 0) 12.dp.roundToPx() else 0
        val fit = viewport - actors.height - gap
        val peek = minOf(TvCastPeek.roundToPx(), actors.height)
        val header = children[0].measure(
            loose.copy(maxHeight = if (fit >= TvHeroFloor.roundToPx() || actors.height == 0) fit.coerceAtLeast(0) else (viewport - peek - gap).coerceAtLeast(0)),
        )
        val castTop = header.height + gap
        layout(constraints.maxWidth, maxOf(viewport, castTop + actors.height)) {
            header.placeRelative(0, 0)
            actors.placeRelative(0, castTop)
        }
    }
}
