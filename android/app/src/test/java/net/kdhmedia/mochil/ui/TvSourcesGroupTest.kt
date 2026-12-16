package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import net.kdhmedia.mochil.jellyfin.JellyfinConnection
import net.kdhmedia.mochil.jellyfin.JellyfinSignIn
import net.kdhmedia.mochil.ui.theme.AppPalette
import net.kdhmedia.mochil.ui.theme.AppThemeMode
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * The TV's Sources pane. A TV has no keypad worth typing a password into, so the only sign-in it offers is the pairing
 * code — these assert the code reaches the screen unaltered and that a failure reads as a sentence rather than as a
 * dead pane with no explanation.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-xhdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class TvSourcesGroupTest {
    @get:Rule val compose = createComposeRule()

    private val connection = JellyfinConnection(
        id = "jf-1",
        name = "Media server",
        serverUrl = "https://jellyfin.example.com",
        userId = "u1",
        deviceId = "d1",
        accessToken = "token-that-must-not-be-drawn",
    )

    @Composable
    private fun Pane(signIn: JellyfinSignIn, connections: List<JellyfinConnection> = emptyList()) {
        MochilTheme(AppThemeSelection(AppPalette.Tide, AppThemeMode.Dark), glow = false, cinema = true) {
            Surface(Modifier.fillMaxSize()) {
                Box(Modifier.fillMaxSize()) {
                    TvSourcesGroup(
                        connections = connections,
                        signIn = signIn,
                        onQuickConnect = {},
                        onCancelPairing = {},
                        onRemove = {},
                        onDismissResult = {},
                    )
                }
            }
        }
    }

    @Test
    fun `the pairing code is shown so it can be typed into a phone`() {
        compose.setContent { Pane(JellyfinSignIn.Pairing("ABC DEF")) }
        compose.onNodeWithText("ABC DEF").assertExists()
        compose.onNodeWithText("Cancel pairing").assertExists()
    }

    @Test
    fun `a saved server is listed by name and can be forgotten`() {
        compose.setContent { Pane(JellyfinSignIn.Idle, listOf(connection)) }
        compose.onNodeWithText("Media server").assertExists()
        compose.onNodeWithText("https://jellyfin.example.com").assertExists()
        compose.onNodeWithText("Remove").assertExists()
        // The token is never drawn: it is only ever a header on the wire.
        compose.onNodeWithText("token-that-must-not-be-drawn").assertDoesNotExist()
    }

    @Test
    fun `a server that cannot be reached says so instead of showing an empty pane`() {
        compose.setContent { Pane(JellyfinSignIn.Failed("The server did not answer at that address.")) }
        compose.onNodeWithText("The server did not answer at that address.").assertExists()
        compose.onNodeWithText("Add a server…").assertExists()
    }
}
