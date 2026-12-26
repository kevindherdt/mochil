package net.kdhmedia.mochil.ui

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.hasScrollAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToNode
import net.kdhmedia.mochil.catalogue.LibrarySummary
import net.kdhmedia.mochil.catalogue.connectionHubSections
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The connected Jellyfin hub (shared by phone and TV): muted section headings above focusable catalog rows. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class ConnectedConnectionHubTest {
    @get:Rule val compose = createComposeRule()

    private val favoriteMovies = LibrarySummary(
        "jellyfin-srv:c1:favorites-movies", "Favorite movies", "movies", 1,
        jellyfinConnectionId = "c1", jellyfinConnectionName = "Living room", jellyfinFavorite = true,
    )
    private val favoriteShows = LibrarySummary(
        "jellyfin-srv:c1:favorites-shows", "Favorite shows", "tv", 8,
        jellyfinConnectionId = "c1", jellyfinConnectionName = "Living room", jellyfinFavorite = true,
    )
    private val movies = LibrarySummary(
        "jellyfin-srv:c1:view-movies", "Films", "movies", 40,
        jellyfinConnectionId = "c1", jellyfinConnectionName = "Living room",
    )
    private val shows = LibrarySummary(
        "jellyfin-srv:c1:view-tv", "Series", "tv", 20,
        jellyfinConnectionId = "c1", jellyfinConnectionName = "Living room",
    )
    private val files = LibrarySummary(
        "jellyfin-srv:c1:view-files", "TorBox", "tv", 105,
        jellyfinConnectionId = "c1", jellyfinConnectionName = "Living room", jellyfinInferredKind = true,
    )
    private val sections = connectionHubSections(listOf(favoriteMovies, favoriteShows, shows, files, movies))

    @Test
    fun `all hub sections and their catalog rows are drawn`() {
        compose.setContent { ConnectedConnectionHub(sections, onOpen = {}, title = "Living room") }

        compose.onNodeWithText("Living room").assertIsDisplayed()
        compose.onNodeWithText("Favorites").assertIsDisplayed()
        compose.onNodeWithText("Favorite movies").assertIsDisplayed()
        compose.onNodeWithText("Favorite shows").assertIsDisplayed()
        compose.onNodeWithText("Movies").assertIsDisplayed()
        compose.onNodeWithText("Films").assertIsDisplayed()
        compose.onNodeWithText("Shows").assertIsDisplayed()
        compose.onNodeWithText("Series").assertIsDisplayed()
        // The list is taller than the test viewport: scroll the lazy column to the last section as a remote would.
        compose.onNode(hasScrollAction()).performScrollToNode(hasText("Files"))
        compose.onNodeWithText("Files").assertIsDisplayed()
        compose.onNodeWithText("TorBox").assertIsDisplayed()
        compose.onNodeWithText("105").assertIsDisplayed()
    }

    @Test
    fun `choosing a hub row opens that library`() {
        var opened: LibrarySummary? = null
        compose.setContent { ConnectedConnectionHub(sections, onOpen = { opened = it }) }

        compose.onNodeWithText("Favorite shows").performClick()

        assertEquals(favoriteShows, opened)
    }
}
