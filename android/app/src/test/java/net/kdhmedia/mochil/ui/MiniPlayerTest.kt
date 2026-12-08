package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.width
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.assertHeightIsEqualTo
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

    @Composable
    private fun Host(title: String) {
        MochilTheme(AppThemeSelection(AppPalette.Tide, AppThemeMode.Dark), glow = false) {
            Surface(Modifier.width(390.dp).testTag("host"), color = MaterialTheme.colorScheme.background) {
                MiniPlayer(
                    state = PlaybackDockState(current = track(title), isPlaying = true),
                    timeline = timeline,
                    onToggle = {},
                    onClose = {},
                    onExpand = {},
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

    @Test fun `golden mini player`() {
        compose.setContent { Host("Main Title") }
        Goldens.assertMatches(compose.onNodeWithTag("host"), "mini-player-tide-dark")
    }
}
