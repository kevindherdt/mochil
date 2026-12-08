package net.kdhmedia.mochil.ui

import androidx.compose.ui.platform.testTag
import androidx.compose.foundation.layout.Box
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import net.kdhmedia.mochil.auth.LoginState
import net.kdhmedia.mochil.testing.Goldens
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

/** The sign-in screen on the palettes with the least and the most contrast, filled in and with an error showing. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h844dp-xxhdpi")
class LoginScreenGoldenTest {
    @get:Rule val compose = createComposeRule()

    private fun screen(palette: AppPalette, mode: AppThemeMode, state: LoginState) {
        compose.setContent {
            MochilTheme(AppThemeSelection(palette, mode), glow = false) {
                Box(Modifier.testTag("host")) {
                    LoginScreen(state, {}, {}, {}, {})
                }
            }
        }
    }

    private val filled = LoginState(serverUrl = "http://mochil.local:8099", username = "kevin", password = "secret")

    @Test fun `golden sign-in Dusk dark`() {
        screen(AppPalette.Dusk, AppThemeMode.Dark, filled)
        Goldens.assertMatches(compose.onNodeWithTag("host"), "login-dusk-dark")
    }

    @Test fun `golden sign-in Latte with an error`() {
        screen(AppPalette.Latte, AppThemeMode.Light, filled.copy(error = "Wrong username or password."))
        Goldens.assertMatches(compose.onNodeWithTag("host"), "login-latte-light-error")
    }

    @Test fun `the title, the fields and the button are all on screen`() {
        screen(AppPalette.Dusk, AppThemeMode.Dark, LoginState())
        compose.onNodeWithText("Connect a Mochil server").assertIsDisplayed()
        compose.onNodeWithText("Server address").assertIsDisplayed()
        compose.onNodeWithText("Username").assertIsDisplayed()
        compose.onNodeWithText("Password").assertIsDisplayed()
        compose.onNodeWithText("Sign in").assertIsDisplayed()
    }
}
