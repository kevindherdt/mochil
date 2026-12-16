package net.kdhmedia.mochil.ui

import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.performClick
import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.playback.PlaybackQualityPreferences
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class PlaybackQualitySettingsBehaviorTest {
    @get:Rule val compose = createComposeRule()

    @Test fun mobileRetainsItsExistingLabels() {
        compose.setContent { MaterialTheme { PlaybackQualitySettings() } }
        compose.onNodeWithText("Wi-Fi").assertIsDisplayed()
        compose.onNodeWithText("Mobile data").assertIsDisplayed()
    }

    @Test fun tvOffersOneQualityRailAndSavesTheProfileATvUses() {
        val context = RuntimeEnvironment.getApplication()
        context.getSharedPreferences("playback_quality", 0).edit().clear().commit()
        compose.setContent { MaterialTheme { PlaybackQualitySettings(television = true) } }
        // A television is on Ethernet or Wi-Fi, so the metered/unmetered pair described a choice it never makes.
        assertTrue(compose.onAllNodesWithText("Unmetered (usually Wi-Fi or Ethernet)").fetchSemanticsNodes().isEmpty())
        assertTrue(compose.onAllNodesWithText("Metered (including cellular)").fetchSemanticsNodes().isEmpty())
        compose.onNodeWithText("Streaming quality").assertIsDisplayed()
        compose.onAllNodesWithText("Low")[0].performClick()
        compose.runOnIdle {
            val saved = PlaybackQualityPreferences(context).load()
            assertEquals(PlaybackQuality.Low, saved.wifi)
        }
    }
}
