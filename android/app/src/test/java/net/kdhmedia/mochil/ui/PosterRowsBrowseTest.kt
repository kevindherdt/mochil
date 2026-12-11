package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilTheme
import net.kdhmedia.mochil.video.BrowseRowLoad
import net.kdhmedia.mochil.video.BrowseRowSettings
import net.kdhmedia.mochil.video.BrowseSearchState
import net.kdhmedia.mochil.video.VideoBrowseShelf
import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoShow
import net.kdhmedia.mochil.video.browsePage
import net.kdhmedia.mochil.video.browseRowKey
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * The phone's poster page, drawn at phone size: the Movies/Series switch, "Continue Playing" first, a heading and posters
 * per catalog with "See all", the catalogs that only filter behind one control, and the search and row editor.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w400dp-h800dp")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class PosterRowsBrowseTest {
    @get:Rule val compose = createComposeRule()

    private fun catalog(id: String, name: String) = VideoCatalog("jellyfin:s:$id", name, "movies", 5)
    private fun item(id: String, title: String, library: String = "jellyfin:s:popular", resume: Double = 0.0) =
        VideoItem(id, library, title, "", 0, 0, 100.0, "", "/s", "", resume, emptyList())

    private val popular = catalog("popular", "Popular")
    private val trending = catalog("trending", "Trending")
    private val year = catalog("year", "By Year")

    private fun shelf(c: VideoCatalog, vararg titles: String) = VideoBrowseShelf(c, items = titles.map { item("${c.libraryId}/$it", it, c.libraryId) })

    @Composable
    private fun Page(
        tab: List<VideoCatalog> = listOf(popular, trending, year),
        loads: Map<String, BrowseRowLoad> = mapOf(
            browseRowKey(popular, false) to BrowseRowLoad.Ready(shelf(popular, "Heat", "Ronin")),
            browseRowKey(trending, false) to BrowseRowLoad.Ready(shelf(trending, "Alien")),
        ),
        resume: List<VideoItem> = emptyList(),
        hasSeries: Boolean = true,
        settings: BrowseRowSettings = BrowseRowSettings(),
        search: BrowseSearchState = BrowseSearchState(),
        actions: PosterRowsActions = PosterRowsActions({ _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> }, {}),
        onSeries: (Boolean) -> Unit = {},
        onOpenFilter: (VideoCatalog) -> Unit = {},
        onToggleRow: (VideoCatalog) -> Unit = {},
    ) {
        MochilTheme(selection = AppThemeSelection()) {
            Surface {
                Box(Modifier.fillMaxSize()) {
                    PosterRowsBrowse(
                        model = PosterRowsModel(false, true, hasSeries, browsePage(tab, settings), resume, loads, settings, search),
                        state = PosterRowsState({ it }, null),
                        actions = actions,
                        onSeries = onSeries,
                        onSearch = {},
                        onToggleRow = onToggleRow,
                        onMoveRow = { _, _ -> },
                        onOpenFilter = onOpenFilter,
                    )
                }
            }
        }
    }

    @Test fun `a row is its catalog's name over its posters with a See all`() {
        compose.setContent { Page() }

        compose.onNodeWithText("Popular").assertIsDisplayed()
        compose.onNodeWithText("Heat").assertIsDisplayed()
        compose.onNodeWithText("Trending").assertIsDisplayed()
        compose.onNodeWithText("Alien").assertIsDisplayed()
    }

    @Test fun `By Year and Language are not rows, they sit behind Filters`() {
        var opened: VideoCatalog? = null
        compose.setContent { Page(onOpenFilter = { opened = it }) }

        assertTrue(compose.onAllNodesWithTextCount("By Year") == 0)
        compose.onNodeWithText("Filters").performClick()
        compose.onNodeWithText("By Year").performClick()

        assertEquals(year, opened)
    }

    @Test fun `Continue Playing is drawn above the first catalog and a poster plays it`() {
        var played: VideoItem? = null
        val resume = listOf(item("r1", "Dune", resume = 40.0))
        compose.setContent {
            Page(resume = resume, actions = PosterRowsActions({ _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> }, { played = it }))
        }

        compose.onNodeWithText("Continue Playing").assertIsDisplayed()
        compose.onNodeWithText("Dune").performClick()

        assertEquals("r1", played?.id)
    }

    @Test fun `tapping a poster opens that title and See all opens the catalog`() {
        var opened: VideoItem? = null
        var all: VideoCatalog? = null
        compose.setContent {
            Page(actions = PosterRowsActions({ _, _ -> }, { _, _ -> }, { all = it }, { opened = it }, { _, _ -> }, {}))
        }

        compose.onNodeWithText("Ronin").performClick()
        compose.onAllNodesWithTextFirst("See all").performClick()

        assertEquals("Ronin", opened?.title)
        assertEquals(popular, all)
    }

    @Test fun `a series poster hands back its catalog and the show`() {
        var chosen: Pair<VideoCatalog, VideoShow>? = null
        val shows = VideoBrowseShelf(popular, shows = listOf(VideoShow("Dark", "Dark", "d", 3, listOf(1), "")))
        compose.setContent {
            Page(
                loads = mapOf(browseRowKey(popular, false) to BrowseRowLoad.Ready(shows)),
                actions = PosterRowsActions({ _, _ -> }, { _, _ -> }, {}, {}, { c, s -> chosen = c to s }, {}),
            )
        }

        compose.onNodeWithText("Dark").performClick()

        assertEquals(popular, chosen?.first)
        assertEquals("Dark", chosen?.second?.name)
    }

    @Test fun `a row that is still out is a heading over placeholders and asks for itself`() {
        val asked = mutableListOf<String>()
        compose.setContent {
            Page(loads = emptyMap(), actions = PosterRowsActions({ c, _ -> asked += c.libraryId }, { _, _ -> }, {}, {}, { _, _ -> }, {}))
        }

        compose.onNodeWithText("Popular").assertIsDisplayed()
        assertEquals(0, compose.onAllNodesWithTextCount("See all"))
        assertTrue(asked.contains(popular.libraryId))
    }

    @Test fun `a row with nothing in it is not drawn`() {
        compose.setContent { Page(loads = mapOf(browseRowKey(popular, false) to BrowseRowLoad.Empty, browseRowKey(trending, false) to BrowseRowLoad.Empty)) }

        assertEquals(0, compose.onAllNodesWithTextCount("Popular"))
    }

    @Test fun `a hidden row is not drawn`() {
        compose.setContent { Page(settings = BrowseRowSettings(hidden = setOf(popular.libraryId))) }

        assertEquals(0, compose.onAllNodesWithTextCount("Popular"))
        compose.onNodeWithText("Trending").assertIsDisplayed()
    }

    @Test fun `the switch is offered only when the server has both tabs`() {
        var series: Boolean? = null
        compose.setContent { Page(onSeries = { series = it }) }
        compose.onNodeWithText("Series").performClick()
        assertEquals(true, series)
    }

    @Test fun `with no series the switch is absent`() {
        compose.setContent { Page(hasSeries = false) }

        assertEquals(0, compose.onAllNodesWithTextCount("Series"))
    }

    @Test fun `search results replace the rows, one group per catalog`() {
        val found = BrowseSearchState(query = "heat", groups = listOf(shelf(trending, "Heat 2")))
        compose.setContent { Page(search = found) }

        compose.onNodeWithContentDescription("Search every catalog").performClick()

        compose.onNodeWithText("Heat 2").assertIsDisplayed()
        compose.onNodeWithText("Trending").assertIsDisplayed()
        assertEquals(0, compose.onAllNodesWithTextCount("Ronin"))
    }

    @Test fun `the row editor lists every catalog, hidden ones too, and toggles one`() {
        var toggled: VideoCatalog? = null
        compose.setContent { Page(settings = BrowseRowSettings(hidden = setOf(trending.libraryId)), onToggleRow = { toggled = it }) }

        compose.onNodeWithContentDescription("Choose which rows to show").performClick()
        val boxes = compose.onAllNodes(androidx.compose.ui.test.isToggleable())

        assertEquals(2, boxes.fetchSemanticsNodes().size)
        boxes[0].assertIsOn()
        boxes[1].assertIsOff()
        boxes[1].performClick()

        assertEquals(trending, toggled)
    }
}

private fun androidx.compose.ui.test.junit4.ComposeContentTestRule.onAllNodesWithTextCount(text: String) =
    onAllNodes(androidx.compose.ui.test.hasText(text)).fetchSemanticsNodes().size

private fun androidx.compose.ui.test.junit4.ComposeContentTestRule.onAllNodesWithTextFirst(text: String) =
    onAllNodes(androidx.compose.ui.test.hasText(text))[0]
