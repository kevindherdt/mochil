package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoShow
import net.kdhmedia.mochil.video.VideoState
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The show page loads the next episode page when the rail nears its end. A failed page leaves the next offset in place
 * and sets the paging error; the old effect was keyed on loadingMore, so every failure restarted it, the fresh
 * snapshotFlow re-emitted the same (total, last) pair, and it asked again without bound.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-mdpi")
class TvAuditC12ShowDetailPagingTest {
    @get:Rule val compose = createComposeRule()

    @Test
    fun `a failed episode page asks for more only once`() {
        val show = VideoShow("Show", "Show", "show", 2, listOf(1), "", overview = "Story")
        val episodes = listOf(
            VideoItem("e1", "tv", "Episode One", "Show", 1, 1, 1440.0, "", "stream", "", 0.0, emptyList()),
            VideoItem("e2", "tv", "Episode Two", "Show", 1, 2, 1440.0, "", "stream", "", 0.0, emptyList()),
        )
        var requests = 0
        var state by mutableStateOf(
            VideoState(
                libraryId = "tv",
                libraryKind = "tv",
                selectedShow = show,
                selectedSeason = 1,
                items = episodes,
                itemNextOffset = 60,
            ),
        )
        val limit = 12
        compose.setContent {
            MaterialTheme {
                Box(Modifier.size(1280.dp, 720.dp)) {
                    TvShowDetail(
                        show = show,
                        state = state,
                        auth = null,
                        artwork = { "" },
                        onSeason = {},
                        onPlay = {},
                        onSetWatched = { _, _ -> },
                        onMore = {
                            requests++
                            state = state.copy(itemLoadingMore = true, itemPagingError = null)
                        },
                        onFocus = {},
                    )
                }
                // The failed request: loading clears and the error is set while the next offset stays unchanged.
                LaunchedEffect(requests) {
                    if (requests in 1 until limit) {
                        state = state.copy(itemLoadingMore = false, itemPagingError = "offline")
                    }
                }
            }
        }
        compose.waitForIdle()
        compose.mainClock.advanceTimeBy(1_000)
        compose.waitForIdle()
        compose.mainClock.advanceTimeBy(1_000)
        compose.waitForIdle()

        assertEquals("a failed page must not loop onMore", 1, requests)
    }
}
