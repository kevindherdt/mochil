package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasAnyDescendant
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToIndex
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.pressKey
import androidx.compose.ui.test.performKeyInput
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilTheme
import net.kdhmedia.mochil.video.BrowseRowLoad
import net.kdhmedia.mochil.video.VideoBrowseShelf
import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoState
import net.kdhmedia.mochil.video.browseRowKey
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-mdpi")
class TvAuditC12JellyfinBrowseTest {
    @get:Rule val compose = createAndroidComposeRule<androidx.activity.ComponentActivity>()

    private fun catalog(id: String, name: String) = VideoCatalog("jellyfin:s:$id", name, "movies", 5)

    private fun movie(id: String, title: String, libraryId: String, finished: Boolean = false, resume: Double = 600.0) =
        VideoItem(
            id = id,
            libraryId = libraryId,
            title = title,
            show = "",
            season = 0,
            episode = 0,
            durationSeconds = 7200.0,
            artworkPath = "/art",
            streamPath = "/stream",
            hlsPath = "",
            resumeSeconds = resume,
            subtitles = emptyList(),
            finished = finished,
            backdropPath = "/backdrop",
        )

    private fun shelf(c: VideoCatalog, vararg items: VideoItem) = VideoBrowseShelf(c, items = items.toList())

    private fun rowsFor(catalogs: List<VideoCatalog>, shelves: List<VideoBrowseShelf>) = TvBrowseRows(
        loads = catalogs.associate { c ->
            browseRowKey(c, false) to (shelves.firstOrNull { it.catalog == c }?.let { BrowseRowLoad.Ready(it) } ?: BrowseRowLoad.Empty)
        },
    )

    @Test
    fun `marking a movie watched from the browse detail updates its control`() {
        val popular = catalog("popular", "Popular")
        val rows = rowsFor(listOf(popular), listOf(shelf(popular, movie("m1", "Heat", popular.libraryId))))
        val calls = mutableListOf<Pair<String, Boolean>>()
        compose.setContent {
            MochilTheme(selection = AppThemeSelection(), cinema = true, glow = false) {
                val input = LocalInputModeManager.current
                LaunchedEffect(Unit) { input.requestInputMode(InputMode.Keyboard) }
                Surface {
                    TvJellyfinBrowse(
                        title = "Server", movies = true, seriesAvailable = false, series = false, onSeries = {},
                        catalogs = listOf(popular), filters = emptyList(), video = VideoState(),
                        actions = TvVideoActions(setWatched = { item, watched -> calls += item.id to watched }),
                        auth = null, artwork = { it }, onOpenCatalog = {}, onOpenShow = { _, _ -> }, onCloseShow = {},
                        rows = rows,
                    )
                }
            }
        }
        compose.waitForIdle()

        val caption = compose.onNodeWithText("Heat").fetchSemanticsNode().boundsInRoot
        compose.onRoot().performTouchInput { click(Offset(caption.center.x, caption.top - 40f)) }
        compose.waitForIdle()
        compose.onNodeWithText("Mark watched").assertIsDisplayed().performClick()
        compose.waitForIdle()

        compose.onNodeWithText("Mark unwatched").assertIsDisplayed()
        assertEquals(listOf("m1" to true), calls)
    }

    @Test
    fun `switching connection drops the old browse page state`() {
        val popularA = catalog("popular", "Popular A")
        val popularB = catalog("popular", "Popular B")
        var title by mutableStateOf("Server A")
        var catalogs by mutableStateOf(listOf(popularA))
        var shelves by mutableStateOf(listOf(shelf(popularA, movie("a1", "Heat A", popularA.libraryId))))
        compose.setContent {
            MochilTheme(selection = AppThemeSelection(), cinema = true, glow = false) {
                val input = LocalInputModeManager.current
                LaunchedEffect(Unit) { input.requestInputMode(InputMode.Keyboard) }
                Surface {
                    TvJellyfinBrowse(
                        title = title, movies = true, seriesAvailable = false, series = false, onSeries = {},
                        catalogs = catalogs, filters = emptyList(), video = VideoState(),
                        actions = TvVideoActions(), auth = null, artwork = { it },
                        onOpenCatalog = {}, onOpenShow = { _, _ -> }, onCloseShow = {},
                        rows = rowsFor(catalogs, shelves),
                    )
                }
            }
        }
        compose.waitForIdle()

        val caption = compose.onNodeWithText("Heat A").fetchSemanticsNode().boundsInRoot
        compose.onRoot().performTouchInput { click(Offset(caption.center.x, caption.top - 40f)) }
        compose.waitForIdle()
        compose.onNodeWithText("Mark watched").assertIsDisplayed()

        compose.runOnIdle {
            title = "Server B"
            catalogs = listOf(popularB)
            shelves = listOf(shelf(popularB, movie("b1", "Dune B", popularB.libraryId)))
        }
        compose.waitForIdle()
        compose.mainClock.advanceTimeBy(500)
        compose.waitForIdle()

        assertTrue(
            "the previous connection's movie detail survived the switch",
            compose.onAllNodesWithText("Mark watched").fetchSemanticsNodes().isEmpty(),
        )
        compose.onNodeWithText("Popular B").assertIsDisplayed()
        compose.onNodeWithText("Dune B").assertIsDisplayed()
    }

    @Test
    fun `returning from a poster keeps the shelf scrolled to it and focused`() {
        val popular = catalog("popular", "Popular")
        val items = (1..12).map { movie("m$it", "Item $it", popular.libraryId, resume = 0.0) }
        val rows = rowsFor(listOf(popular), listOf(shelf(popular, *items.toTypedArray())))
        compose.setContent {
            MochilTheme(selection = AppThemeSelection(), cinema = true, glow = false) {
                val input = LocalInputModeManager.current
                LaunchedEffect(Unit) { input.requestInputMode(InputMode.Keyboard) }
                Surface {
                    TvJellyfinBrowse(
                        title = "Server", movies = true, seriesAvailable = false, series = false, onSeries = {},
                        catalogs = listOf(popular), filters = emptyList(), video = VideoState(),
                        actions = TvVideoActions(), auth = null, artwork = { it },
                        onOpenCatalog = {}, onOpenShow = { _, _ -> }, onCloseShow = {},
                        rows = rows,
                    )
                }
            }
        }
        compose.waitForIdle()

        val shelfRow = hasScrollToIndexAction() and hasAnyDescendant(hasText("Item 1")) and
            !hasAnyDescendant(hasText("Popular"))
        compose.onNode(shelfRow).performScrollToIndex(9)
        compose.waitForIdle()
        compose.onNodeWithText("Item 10").assertIsDisplayed()

        val caption = compose.onNodeWithText("Item 10").fetchSemanticsNode().boundsInRoot
        compose.onRoot().performTouchInput { click(Offset(caption.center.x, caption.top - 40f)) }
        compose.waitForIdle()
        compose.onNodeWithText("Play").assertIsDisplayed()

        compose.activityRule.scenario.onActivity { it.onBackPressedDispatcher.onBackPressed() }
        compose.waitForIdle()
        compose.mainClock.advanceTimeBy(1_000)
        compose.waitForIdle()

        compose.onNodeWithText("Item 10").assertIsDisplayed()
        compose.onNode(hasContentDescription("Artwork for Item 10") and hasClickAction()).assertIsFocused()
    }
}
