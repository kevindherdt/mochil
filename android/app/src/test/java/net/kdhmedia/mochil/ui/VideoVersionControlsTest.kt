package net.kdhmedia.mochil.ui

import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoVersionChoice
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** The phone chooser's controls: a chip changes the view the dialog is drawn for, and a television gets none. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w411dp-h891dp-xxhdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class VideoVersionControlsTest {
    @get:Rule val compose = createComposeRule()

    private val item = VideoItem("ep", "tv", "Episode Four", "Silo", 1, 4, 3000.0, "", "stream", "", 0.0, emptyList())

    private fun copy(id: String, height: Int, cached: Boolean?) = VideoPlaybackVersion(
        id = id, label = id, height = height, sizeBytes = 5L * 1_073_741_824L, cached = cached, url = "https://example.test/$id",
    )

    private val choice = VideoVersionChoice(
        item,
        listOf(copy("uhd", 2160, true), copy("fhd", 1080, true), copy("cold", 1080, false)),
    )

    @Test fun aChipChangesTheViewAndTheCountFollowsIt() {
        var latest = VersionView()
        compose.setContent {
            MaterialTheme {
                var view by remember { mutableStateOf(VersionView()) }
                VideoVersionDialog(choice, false, {}, {}, view = view, onView = { view = it; latest = it })
            }
        }
        compose.waitForIdle()
        compose.onNodeWithText("Versions (2 of 3)").assertExists()
        compose.onNodeWithText("4K").performClick()
        compose.waitForIdle()
        assertEquals(VersionTier.Uhd, latest.tier)
        compose.onNodeWithText("Versions (1 of 3)").assertExists()
    }

    @Test fun aTelevisionShowsNoControls() {
        compose.setContent { MaterialTheme { VideoVersionDialog(choice, true, {}, {}) } }
        compose.waitForIdle()
        compose.onNodeWithText("Ready only", substring = true).assertDoesNotExist()
        compose.onNodeWithText("Versions (3)").assertExists()
    }

    @Test fun aTitleWithNoCopiesSaysWhyAndCanBeRetried() {
        val refused = VideoVersionChoice(item, listOf(VideoPlaybackVersion(id = "n", label = "Not playable", notice = "Every addon timed out.")))
        var retried = 0
        compose.setContent {
            MaterialTheme { VideoVersionDialog(refused, false, {}, {}, view = VersionView(), onView = {}, onRetry = { retried++ }) }
        }
        compose.waitForIdle()
        compose.onNodeWithText("Every addon timed out.").assertExists()
        compose.onNodeWithText("Ready only", substring = true).assertDoesNotExist()
        compose.onNodeWithText("Retry").performClick()
        assertEquals(1, retried)
    }

    @Test fun theCapChipStepsThroughTheChoicesAndTheHeadingNamesWhatWasLeftOut() {
        val many = (1..30).map { copy("u$it", 2160, true) }
        var latest = VersionView(perTier = 10)
        compose.setContent {
            MaterialTheme {
                var view by remember { mutableStateOf(VersionView(perTier = 10)) }
                VideoVersionDialog(VideoVersionChoice(item, many), false, {}, {}, view = view, onView = { view = it; latest = it })
            }
        }
        compose.waitForIdle()
        compose.onNodeWithText("Showing 4K 10 of 30").assertExists()
        compose.onNodeWithText("10 per size").performClick()
        compose.waitForIdle()
        assertEquals(25, latest.perTier)
        compose.onNodeWithText("Showing 4K 25 of 30").assertExists()
    }
}
