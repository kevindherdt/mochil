package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.width
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.assertHasClickAction
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.assertHeightIsEqualTo
import androidx.compose.ui.test.assertWidthIsEqualTo
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeUp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import androidx.compose.ui.test.assertWidthIsAtLeast
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.flow.MutableStateFlow
import net.kdhmedia.mochil.audio.AudioTrack
import net.kdhmedia.mochil.playback.PlaybackDockState
import net.kdhmedia.mochil.playback.PlaybackTimelineState
import net.kdhmedia.mochil.testing.Goldens
import net.kdhmedia.mochil.ui.theme.AppPalette
import net.kdhmedia.mochil.ui.theme.AppThemeMode
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilChrome
import net.kdhmedia.mochil.ui.theme.MochilTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * The mini player is a band of the design system's height (`chrome.playerMiniHeight`), not of its own choosing, and the
 * track keeps the band: two 48dp buttons and their gutters are the whole of what the bar may spend on controls. The
 * web's bar is the same 96dp (design/tokens.json), so the two surfaces line up.
 */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h844dp-xxhdpi")
class MiniPlayerTest {
    @get:Rule val compose = createComposeRule()

    private fun track(title: String) = AudioTrack(
        id = "track-1",
        libraryId = "audio",
        title = title,
        artist = "Vangelis",
        album = "Blade Runner",
        durationSeconds = 238.0,
    )

    private val timeline = MutableStateFlow(PlaybackTimelineState(positionMs = 42_000, durationMs = 238_000))

    private var toggles = 0
    private var closes = 0
    private var expands = 0

    @Composable
    private fun Host(title: String, playing: Boolean = true) {
        MochilTheme(AppThemeSelection(AppPalette.Tide, AppThemeMode.Dark), glow = false) {
            Surface(Modifier.width(390.dp).testTag("host"), color = MaterialTheme.colorScheme.background) {
                MiniPlayer(
                    state = PlaybackDockState(current = track(title), isPlaying = playing),
                    timeline = timeline,
                    onToggle = { toggles++ },
                    onClose = { closes++ },
                    onExpand = { expands++ },
                    navigationInset = false,
                )
            }
        }
    }

    @Test fun `the bar is the design system's player height`() {
        compose.setContent { Host("Main Title") }
        compose.onNodeWithTag("host").assertHeightIsEqualTo(MochilChrome.playerMiniHeight)
    }

    @Test fun `the track keeps the bar's width`() {
        // A title long enough to ellipsise, so the text node is measured against what the bar leaves it: 390 less the
        // 20dp/8dp gutters and two 48dp buttons with their 12dp gaps is 242dp. 220dp fails the moment a third control
        // (or a wider gutter) starts eating the bar.
        val title = "Kensington Nights (Extended Mix) — Live at the Roundhouse"
        compose.setContent { Host(title) }
        compose.onNodeWithText(title, useUnmergedTree = true).assertWidthIsAtLeast(220.dp)
    }

    @Test fun `the bar spans the screen from edge to edge`() {
        compose.setContent { Host("Main Title") }
        compose.onNodeWithTag("host").assertWidthIsEqualTo(390.dp)
        compose.onNodeWithTag("mini-player").assertWidthIsEqualTo(390.dp)
    }

    @Test fun `pause is the biggest target and stop sits beside it, clear of it`() {
        compose.setContent { Host("Main Title") }
        val pause = compose.onNodeWithContentDescription("Pause").assertHasClickAction()
        pause.assertWidthIsAtLeast(56.dp).assertHeightIsAtLeast(56.dp)
        val stop = compose.onNodeWithContentDescription("Stop and close player").assertHasClickAction()
        stop.assertWidthIsAtLeast(48.dp).assertHeightIsAtLeast(48.dp)
        val gap = stop.getUnclippedBoundsInRoot().left - pause.getUnclippedBoundsInRoot().right
        assertTrue("pause and stop must be 12dp apart, were $gap", gap >= 12.dp)
        assertTrue(stop.getUnclippedBoundsInRoot().right <= 390.dp)
    }

    @Test fun `the buttons do what they say`() {
        compose.setContent { Host("Main Title", playing = false) }
        compose.onNodeWithContentDescription("Play").performClick()
        compose.onNodeWithContentDescription("Stop and close player").performClick()
        assertEquals(1, toggles)
        assertEquals(1, closes)
        assertEquals(0, expands)
    }

    @Test fun `the bar says it opens and a tap or a swipe up opens it`() {
        compose.setContent { Host("Main Title") }
        compose.onNodeWithContentDescription("Drag up or tap to open the player", useUnmergedTree = true).assertExists()
        compose.onNodeWithTag("mini-player").performClick()
        assertEquals(1, expands)
        compose.onNodeWithTag("mini-player").performTouchInput { swipeUp() }
        assertEquals(2, expands)
    }

    @Test fun `golden mini player`() {
        compose.setContent { Host("Main Title") }
        Goldens.assertMatches(compose.onNodeWithTag("host"), "mini-player-tide-dark")
    }
}
