package net.kdhmedia.mochil.ui

import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.snapshotFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import net.kdhmedia.mochil.video.VideoState

/**
 * Asks for the next episode page when the show rail nears its end.
 *
 * Keyed on the rail alone, with the latest state read through rememberUpdatedState: keying it on loadingMore restarted
 * the collector on every failed page, whose fresh snapshotFlow re-emitted the same (total, last) pair and asked onMore()
 * without bound. lastAsked remembers the total it was last asked about, as TvMediaGrid does.
 */
@Composable
internal fun TvShowRailPaging(railState: LazyListState, state: VideoState, onMore: () -> Unit) {
    val currentState by rememberUpdatedState(state)
    val currentOnMore by rememberUpdatedState(onMore)
    val lastAsked = remember(railState) { intArrayOf(-1) }
    LaunchedEffect(railState) {
        snapshotFlow { railState.layoutInfo.let { it.totalItemsCount to (it.visibleItemsInfo.lastOrNull()?.index ?: -1) } }
            .distinctUntilChanged()
            .collect { (total, last) ->
                val current = currentState
                if (current.nextOffset == null || current.loadingMore || current.pagingError != null) return@collect
                if (total <= 0 || total == lastAsked[0]) return@collect
                if (last >= total - 3) {
                    lastAsked[0] = total
                    currentOnMore()
                }
            }
    }
}
