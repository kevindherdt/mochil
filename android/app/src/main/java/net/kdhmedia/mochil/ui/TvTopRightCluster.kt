package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.ui.theme.MochilSpace

/** The 5% safe area of a 960dp panel: the one number every TV edge and the corner cluster keep clear. */
internal val TvSafeMargin = 48.dp

/** Top edge of the corner cluster, measured from the panel rather than from a screen's own header. */
internal val TvChromeTopMargin = 40.dp

/** Space between two controls in the corner, and the smallest slot a control may claim. */
internal val TvChromeGap = MochilSpace.s16
internal val TvChromeTarget = 40.dp

/**
 * The most the corner may claim from a screen's top bar: a browse-mode picker, a search button and the clock at 14sp,
 * measured on the 960dp panel, plus one gap of daylight. A screen ends its header this far from the panel edge.
 *
 * It is a reserve and not a measurement on purpose. Reading the cluster's measured width back into a screen's header
 * made the two layouts each other's input, and the composition never settled.
 */
internal val TvCornerReserve = 176.dp

/** Test tag on the cluster row, so a test can measure the band the screens must stay clear of. */
internal const val TvTopRightClusterTag = "tv-top-right-cluster"

/** One control a screen contributes to the corner: the frame owns where it lands, the screen only says what it is. */
internal class TvCornerControl(val id: String, val content: @Composable () -> Unit)

/**
 * The corner's layout model. Before this existed the clock, the library's search button and its browse-mode picker
 * were each placed by their own absolute offset, and all three landed in the same 560px of a 4K panel: the clock drew
 * over the search glyph. A screen now hands its controls to the frame and the frame lays them out in one row.
 */
internal class TvTopRightClusterState {
    private val contributions = LinkedHashMap<Any, List<TvCornerControl>>()

    /**
     * Bumped on every contribution. The cluster row reads it, which is how a control a screen hands over reaches the
     * corner. It must stay a plain map behind a counter rather than a snapshot list: a screen reads the list to decide
     * whether to re-register, and a state write from a scope that read that same state re-invalidates itself - the
     * frame then recomposes until the test's idling resource gives up.
     */
    private var revision by mutableIntStateOf(0)

    internal val controls: List<TvCornerControl> get() = revision.let { contributions.values.flatten() }

    internal fun contribute(owner: Any, controls: List<TvCornerControl>) {
        contributions[owner] = controls
        revision++
    }

    internal fun withdraw(owner: Any) {
        if (contributions.remove(owner) != null) revision++
    }
}

internal val LocalTvTopRightCluster = compositionLocalOf<TvTopRightClusterState?> { null }

/**
 * Adds controls to the corner cluster for as long as this screen is composed. Re-registering is expected: the content
 * lambdas close over the screen's own state (an open search field, a query that is no longer blank) and are refreshed
 * on every recomposition, and they are withdrawn when the screen leaves the composition.
 */
@Composable
internal fun TvTopRightControls(vararg controls: TvCornerControl) {
    val cluster = LocalTvTopRightCluster.current ?: return
    val owner = remember { Any() }
    // Contributed inline instead of from an effect: the frame composes the cluster after the screens inside its Box, so
    // the corner holds this pass's controls by the time it lays out. Deferring to SideEffect left the search button's
    // FocusRequester unattached for one frame, and the restore-focus effect that closes the search field runs in that
    // same frame - it would ask a requester that no longer holds a node.
    cluster.contribute(owner, controls.toList())
    DisposableEffect(cluster) { onDispose { cluster.withdraw(owner) } }
}

/**
 * One row, one owner: controls contributed by the current screen, then the clock. Placed at the top end of the panel by
 * [TvConnectedApp]; the safe margins live here so no screen can put its own control in the overscan band.
 *
 * [clock] is a seam for the screenshot golden: the shipped clock reads the wall clock, which a recorded image cannot
 * hold, so the golden passes a fixed reading and measures the row's geometry around it.
 */
@Composable
internal fun TvTopRightCluster(
    state: TvTopRightClusterState,
    modifier: Modifier = Modifier,
    clock: @Composable () -> Unit = { TvStatusCluster() },
) {
    Row(
        modifier
            .testTag(TvTopRightClusterTag)
            .padding(end = TvSafeMargin, top = TvChromeTopMargin),
        horizontalArrangement = Arrangement.spacedBy(TvChromeGap),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        state.controls.forEach { control ->
            Box(Modifier.defaultMinSize(minWidth = TvChromeTarget, minHeight = TvChromeTarget)) { control.content() }
        }
        clock()
    }
}

/**
 * How far a screen's top bar has to end short of the panel edge to keep clear of the cluster. Constant, so a screen's
 * header and the corner cannot lay each other out.
 */
internal fun tvTopRightInset(): Dp = TvSafeMargin + TvCornerReserve
