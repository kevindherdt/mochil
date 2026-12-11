package net.kdhmedia.mochil.ui

import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilTheme
import net.kdhmedia.mochil.video.BrowseRowLoad
import net.kdhmedia.mochil.video.BrowseSearchState
import net.kdhmedia.mochil.video.VideoBrowseShelf
import net.kdhmedia.mochil.video.browseRowKey
import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * A server opened on the television is a Movies/Series choice over titled poster shelves, not a page of chips.
 *
 * Checked at the size the app is designed for (960x540 dp): the server's name, the two tabs, and a shelf per catalog
 * that answered, each with its own title and a "See all". Rows that did not answer are not in the list the screen is
 * handed, so what it must prove is that it draws exactly those and says so plainly when there are none.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-mdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class TvJellyfinBrowseTest {
    @get:Rule val compose = createComposeRule()

    private fun catalog(id: String, name: String) = VideoCatalog("jellyfin:s:$id", name, "movies", 5)

    private fun shelf(id: String, name: String, vararg titles: String) = VideoBrowseShelf(
        catalog(id, name),
        items = titles.mapIndexed { i, title ->
            VideoItem("$id-$i", "jellyfin:s:$id", title, "", 0, 0, 0.0, "", "/s", "", 0.0, emptyList())
        },
    )

    @Composable
    private fun Screen(
        catalogs: List<VideoCatalog>,
        shelves: List<VideoBrowseShelf>,
        filters: List<VideoCatalog> = emptyList(),
        resume: List<VideoItem> = emptyList(),
        onPlay: (VideoItem) -> Unit = {},
        seriesAvailable: Boolean = true,
        series: Boolean = false,
        onSeries: (Boolean) -> Unit = {},
        onOpenCatalog: (VideoCatalog) -> Unit = {},
        rows: TvBrowseRows? = null,
    ) {
        MochilTheme(selection = AppThemeSelection(), cinema = true, glow = false) {
            Surface {
                TvJellyfinBrowse(
                    title = "AIOStreams",
                    movies = true,
                    seriesAvailable = seriesAvailable,
                    series = series,
                    onSeries = onSeries,
                    catalogs = catalogs,
                    filters = filters,
                    resume = resume,
                    video = VideoState(),
                    actions = TvVideoActions(play = onPlay),
                    auth = null,
                    artwork = { it },
                    onOpenCatalog = onOpenCatalog,
                    onOpenShow = { _, _ -> },
                    onCloseShow = {},
                    rows = rows ?: TvBrowseRows(
                        loads = catalogs.associate { c ->
                            browseRowKey(c, series) to (shelves.firstOrNull { it.catalog == c }?.let { BrowseRowLoad.Ready(it) } ?: BrowseRowLoad.Empty)
                        },
                    ),
                )
            }
        }
    }

    @Test
    fun `each catalog that answered is a titled shelf under the server name`() {
        val rows = listOf(
            shelf("popular", "Popular", "Heat", "Ronin"),
            shelf("recent", "Recently Added", "Alien"),
            shelf("netflix", "Netflix", "Roma"),
        )
        compose.setContent { Screen(rows.map { it.catalog }, rows) }

        compose.onNodeWithText("AIOStreams").assertIsDisplayed()
        compose.onNodeWithText("Movies").assertIsDisplayed()
        compose.onNodeWithText("Series").assertIsDisplayed()
        // Two shelves fill a 540dp screen under the header; the third is a scroll away, which is what a page of rows is.
        listOf("Popular", "Recently Added").forEach { compose.onNodeWithText(it).assertIsDisplayed() }
        compose.onNodeWithText("Heat").assertIsDisplayed()
    }

    @Test
    fun `a catalog with no row is not drawn`() {
        val answered = listOf(shelf("popular", "Popular", "Heat"))
        val asked = answered.map { it.catalog } + catalog("dead", "Dead view")
        compose.setContent { Screen(asked, answered) }

        compose.onNodeWithText("Popular").assertIsDisplayed()
        assertTrue(compose.onAllNodesWithText("Dead view").fetchSemanticsNodes().isEmpty())
        assertEquals(1, compose.onAllNodesWithText("See all").fetchSemanticsNodes().size)
    }

    @Test
    fun `a server with no libraries says so on one line`() {
        compose.setContent { Screen(catalogs = emptyList(), shelves = emptyList(), seriesAvailable = false) }

        compose.onNodeWithText("This server has no libraries").assertIsDisplayed()
        assertTrue(compose.onAllNodesWithText("See all").fetchSemanticsNodes().isEmpty())
    }

    @Test
    fun `the Series tab asks for series and See all opens that catalog`() {
        var series: Boolean? = null
        var opened: VideoCatalog? = null
        val rows = listOf(shelf("popular", "Popular", "Heat"))
        compose.setContent {
            Screen(rows.map { it.catalog }, rows, onSeries = { series = it }, onOpenCatalog = { opened = it })
        }

        compose.onNodeWithText("Series").performClick()
        compose.onNodeWithText("See all").performClick()

        assertEquals(true, series)
        assertEquals("jellyfin:s:popular", opened?.libraryId)
    }

    @Test
    fun `a server with only films offers no Series tab`() {
        val rows = listOf(shelf("popular", "Popular", "Heat"))
        compose.setContent { Screen(rows.map { it.catalog }, rows, seriesAvailable = false) }

        assertTrue(compose.onAllNodesWithText("Series").fetchSemanticsNodes().isEmpty())
    }

    @Test
    fun `Language and By Year sit behind Filters instead of being shelves`() {
        var opened: VideoCatalog? = null
        val rows = listOf(shelf("popular", "Popular", "Heat"))
        val filters = listOf(catalog("year", "By Year"), catalog("lang", "Language"))
        compose.setContent { Screen(rows.map { it.catalog }, rows, filters = filters, onOpenCatalog = { opened = it }) }

        assertTrue(compose.onAllNodesWithText("By Year").fetchSemanticsNodes().isEmpty())
        compose.onNodeWithText("Filters").performClick()
        compose.onNodeWithText("By Year").assertIsDisplayed()
        compose.onNodeWithText("By Year").performClick()

        assertEquals("jellyfin:s:year", opened?.libraryId)
    }

    private fun resuming(id: String, title: String, show: String = "", episode: Int = 0, episodeTitle: String = "") =
        VideoItem(id, "jellyfin:s:popular", title, show, if (episode > 0) 1 else 0, episode, 3600.0, "/art", "/s", "", 1800.0, emptyList(), episodeTitle = episodeTitle)

    @Test
    fun `Continue Playing is the first shelf and plays the title from where it stopped`() {
        var played: VideoItem? = null
        val rows = listOf(shelf("popular", "Popular", "Heat"))
        val resume = listOf(resuming("r1", "Ronin"))
        compose.setContent { Screen(rows.map { it.catalog }, rows, resume = resume, onPlay = { played = it }) }

        compose.onNodeWithText("Continue Playing").assertIsDisplayed()
        compose.onNodeWithText("Popular").assertIsDisplayed()
        compose.onNodeWithContentDescription("Artwork for Ronin").performClick()

        assertEquals("r1", played?.id)
    }

    @Test
    fun `an episode on Continue Playing names its series and place`() {
        val resume = listOf(resuming("e1", "Severance", show = "Severance", episode = 2, episodeTitle = "Half Loop"))
        compose.setContent { Screen(emptyList(), emptyList(), resume = resume, series = true) }

        compose.onNodeWithText("Severance").assertIsDisplayed()
        compose.onNodeWithText("S1E2 · Half Loop").assertIsDisplayed()
    }

    @Test
    fun `nothing part-way through draws no Continue Playing heading`() {
        val rows = listOf(shelf("popular", "Popular", "Heat"))
        compose.setContent { Screen(rows.map { it.catalog }, rows) }

        assertTrue(compose.onAllNodesWithText("Continue Playing").fetchSemanticsNodes().isEmpty())
    }

    @Test
    fun `a row still out draws its heading over placeholders and asks for itself once`() {
        val asked = mutableListOf<String>()
        val popular = catalog("popular", "Popular")
        compose.setContent {
            Screen(listOf(popular), emptyList(), rows = TvBrowseRows(onNeed = { c, _ -> asked += c.libraryId }))
        }

        compose.onNodeWithText("Popular").assertIsDisplayed()
        assertTrue(compose.onAllNodesWithText("See all").fetchSemanticsNodes().isEmpty())
        assertEquals(listOf("jellyfin:s:popular"), asked)
    }

    @Test
    fun `rows scrolled far below the fold are not asked for`() {
        val asked = mutableListOf<String>()
        val many = (1..30).map { catalog("c$it", "Row $it") }
        compose.setContent { Screen(many, emptyList(), rows = TvBrowseRows(onNeed = { c, _ -> asked += c.libraryId })) }
        compose.waitForIdle()

        assertTrue("asked ${asked.size} of 30 rows", asked.size in 1..10)
    }

    @Test
    fun `Search shows the groups the search found, one shelf per catalog`() {
        val found = BrowseSearchState(
            query = "heat",
            groups = listOf(shelf("popular", "Popular", "Heat"), shelf("recent", "Recently Added", "Heat 2")),
        )
        val popular = catalog("popular", "Popular")
        compose.setContent { Screen(listOf(popular), emptyList(), rows = TvBrowseRows(search = found)) }

        compose.onNodeWithText("Search").performClick()

        compose.onNodeWithText("Heat").assertIsDisplayed()
        compose.onNodeWithText("Recently Added").assertIsDisplayed()
    }
}
