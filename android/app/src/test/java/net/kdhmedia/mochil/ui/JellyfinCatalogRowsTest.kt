package net.kdhmedia.mochil.ui

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoSection
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The browse screen of a Jellyfin connection: the sections it was handed and the catalogs under them, drawn as the rows
 * the rail entry opens into. Choosing a row hands the catalog back so the existing grid can show it — the rows decide
 * nothing about what a catalog contains.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class JellyfinCatalogRowsTest {
    @get:Rule val compose = createComposeRule()

    private val films = VideoCatalog("jellyfin:abc:1", "Films", "movies", 40)
    private val shows = VideoCatalog("jellyfin:abc:2", "Shows", "tvshows", 90)
    private val sections = listOf(VideoSection("Movies", listOf(films)), VideoSection("Series", listOf(shows)))

    @Test
    fun `every section and its catalogs are drawn`() {
        compose.setContent { JellyfinCatalogRows(sections, onOpen = {}) }

        compose.onNodeWithText("Movies").assertIsDisplayed()
        compose.onNodeWithText("Films").assertIsDisplayed()
        compose.onNodeWithText("Series").assertIsDisplayed()
        compose.onNodeWithText("Shows").assertIsDisplayed()
    }

    @Test
    fun `choosing a catalog hands back that catalog`() {
        var opened: VideoCatalog? = null
        compose.setContent { JellyfinCatalogRows(sections, onOpen = { opened = it }) }

        compose.onNodeWithText("Shows").performClick()

        assertEquals(shows, opened)
    }

    @Test
    fun `a server with no catalogs draws no headings`() {
        compose.setContent { JellyfinCatalogRows(emptyList(), onOpen = {}) }

        compose.onNodeWithText("Movies").assertDoesNotExist()
    }

    @Test
    fun `two sections with the same title both draw`() {
        // Two mixed catalogs can share a name ("Anime" from two sources), and a mixed catalog can be named "Movies",
        // which is also a fixed heading. The rows are keyed on catalog ids, so this is two headings, not a lazy-list
        // key collision (which throws during composition and takes the whole screen down).
        val first = VideoCatalog("jellyfin:abc:3", "Anime A", "movies", 12)
        val second = VideoCatalog("jellyfin:abc:4", "Anime B", "movies", 8)
        val sameTitle = listOf(VideoSection("Anime", listOf(first)), VideoSection("Anime", listOf(second)))

        var opened: VideoCatalog? = null
        compose.setContent { JellyfinCatalogRows(sameTitle, onOpen = { opened = it }) }

        compose.onNodeWithText("Anime A").assertIsDisplayed()
        compose.onNodeWithText("Anime B").assertIsDisplayed()
        compose.onNodeWithText("Anime B").performClick()
        assertEquals(second, opened)
    }
}
