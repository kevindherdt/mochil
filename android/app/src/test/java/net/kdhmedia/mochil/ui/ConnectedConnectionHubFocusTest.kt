package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import net.kdhmedia.mochil.catalogue.LibrarySummary
import net.kdhmedia.mochil.catalogue.connectionHubSections
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** On TV the sectioned connection hub must hand the ring to its first row, or the row the viewer left. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-mdpi")
class ConnectedConnectionHubFocusTest {
    @get:Rule val compose = createComposeRule()

    private val favoriteMovies = LibrarySummary(
        "jellyfin-srv:c1:favorites-movies", "Favorite movies", "movies", 1,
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
    private val sections = connectionHubSections(listOf(favoriteMovies, shows, movies))

    @Composable
    private fun Host(content: @Composable () -> Unit) {
        MochilTheme(selection = AppThemeSelection(), cinema = true, glow = false) {
            val input = LocalInputModeManager.current
            LaunchedEffect(Unit) { input.requestInputMode(InputMode.Keyboard) }
            Box(Modifier.fillMaxSize()) { content() }
        }
    }

    private fun settle() {
        compose.waitForIdle()
        compose.mainClock.advanceTimeBy(1000)
        compose.waitForIdle()
    }

    @Test
    fun `opening the hub focuses its first row`() {
        compose.setContent {
            Host { ConnectedConnectionHub(sections, onOpen = {}, title = "Living room", focusOnOpen = true) }
        }
        settle()
        compose.onNodeWithText("Favorite movies").assertIsFocused()
    }

    @Test
    fun `returning from an opened catalog focuses the row that was left`() {
        val visible = mutableStateOf(true)
        val focusKey = mutableStateOf<String?>(null)
        compose.setContent {
            Host {
                if (visible.value) {
                    ConnectedConnectionHub(
                        sections,
                        onOpen = { visible.value = false },
                        title = "Living room",
                        focusOnOpen = true,
                        initialFocusKey = focusKey.value,
                        onRowFocused = { focusKey.value = it },
                    )
                }
            }
        }
        settle()
        compose.onNodeWithText("Films").performClick()
        settle()
        compose.runOnIdle { visible.value = true }
        settle()
        compose.onNodeWithText("Films").assertIsFocused()
    }
}
