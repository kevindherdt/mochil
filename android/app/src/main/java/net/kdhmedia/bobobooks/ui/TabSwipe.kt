package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp

/** The tab a horizontal swipe lands on: a swipe left goes to the next tab, right to the previous, and a short or edge swipe stays put. */
internal fun <T> tabAfterSwipe(tabs: List<T>, current: T, deltaPx: Float, thresholdPx: Float): T {
    val index = tabs.indexOf(current)
    if (index < 0 || kotlin.math.abs(deltaPx) < thresholdPx) return current
    return tabs[(index + if (deltaPx < 0) 1 else -1).coerceIn(0, tabs.lastIndex)]
}

/**
 * Lets a swipe sideways move between [tabs]. Lists and rows inside that scroll sideways keep their own swipes, because they take the gesture first;
 * only a swipe nothing else wanted changes tab.
 */
@Composable
internal fun <T> Modifier.swipeBetweenTabs(tabs: List<T>, current: T, onTab: (T) -> Unit): Modifier {
    val threshold = with(LocalDensity.current) { 72.dp.toPx() }
    var travelled by remember { mutableFloatStateOf(0f) }
    val state = rememberDraggableState { travelled += it }
    return draggable(
        state, Orientation.Horizontal,
        onDragStarted = { travelled = 0f },
        onDragStopped = {
            val next = tabAfterSwipe(tabs, current, travelled, threshold)
            travelled = 0f
            if (next != current) onTab(next)
        },
    )
}
