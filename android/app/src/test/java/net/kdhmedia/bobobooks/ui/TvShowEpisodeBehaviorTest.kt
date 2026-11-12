package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.unit.dp
import net.kdhmedia.bobobooks.video.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.junit.Assert.assertTrue

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w1280dp-h720dp")
class TvShowEpisodeBehaviorTest {
    @get:Rule val compose = createComposeRule()
    private fun episode(id: String, description: String) = VideoItem(id, "tv", id, "Show", 1, 1, 0.0, "", "", "", 0.0, emptyList(), overview = description)

    @Test fun episodesAreVisibleBeforeCastOnInitialViewport() {
        val show = VideoShow("Show", "Show", "id", 2, listOf(1), "", overview = "Show story")
        val state = VideoState(items = listOf(episode("Episode One", "First story"), episode("Episode Two", "Second story")), details = mapOf("show:Show" to VideoTitleDetails(cast = listOf(VideoCastMember("Actor One", "Hero")))))
        compose.setContent { MaterialTheme { Box(Modifier.size(1280.dp, 720.dp)) {
            TvShowDetail(show, state, null, { "" }, {}, {}, { _, _ -> }, {}, {})
        } } }
        compose.onNodeWithText("Episode One").assertIsDisplayed()
        val episodeBounds = compose.onNodeWithText("Episode One").getUnclippedBoundsInRoot()
        val castBounds = compose.onNodeWithText("Actor One").getUnclippedBoundsInRoot()
        assertTrue("Cast must follow episodes: episode=$episodeBounds cast=$castBounds", castBounds.top > episodeBounds.bottom)
    }

    @Test fun showControlsUseCompactVisualsAndKeepRemoteTargets() {
        val show = VideoShow("Show", "Show", "id", 2, listOf(1, 2), "")
        val state = VideoState(items = listOf(episode("Episode One", "First story")), selectedSeason = 1)
        var played = false
        var selected = 0
        compose.setContent { MaterialTheme { Box(Modifier.size(1280.dp, 720.dp)) {
            TvShowDetail(show, state, null, { "" }, { selected = it }, { played = true }, { _, _ -> }, {}, {})
        } } }
        for (label in listOf("Play", "Season 1")) {
            val target = compose.onNodeWithText(label).getUnclippedBoundsInRoot()
            val visual = compose.onNodeWithTag("compact-$label", useUnmergedTree = true).getUnclippedBoundsInRoot()
            assertTrue("$label target too small: $target", target.bottom - target.top >= 48.dp)
            assertTrue("$label target too narrow: $target", target.right - target.left >= 48.dp)
            assertTrue("$label visual too large: $visual", visual.bottom - visual.top <= 36.dp)
        }
        compose.onNodeWithText("Play").performSemanticsAction(SemanticsActions.RequestFocus).assertIsFocused().performKeyInput { pressKey(Key.Enter); pressKey(Key.DirectionRight) }
        compose.onNodeWithText("Season 1").assertIsFocused().performKeyInput { pressKey(Key.DirectionRight) }
        compose.onNodeWithText("Season 2").assertIsFocused().performKeyInput { pressKey(Key.Enter) }
        compose.runOnIdle { assertTrue(played); assertTrue(selected == 2) }
    }

    @Test fun remoteTraversesEpisodesThenCastAndBack() {
        val show = VideoShow("Show", "Show", "id", 2, listOf(1), "", overview = "Show story")
        val state = VideoState(items = listOf(episode("Episode One", "First story"), episode("Episode Two", "Second story")), details = mapOf("show:Show" to VideoTitleDetails(cast = listOf(VideoCastMember("Actor One", "Hero")))))
        compose.setContent { MaterialTheme { Box(Modifier.size(1280.dp, 720.dp)) {
            TvShowDetail(show, state, null, { "" }, {}, {}, { _, _ -> }, {}, {})
        } } }
        compose.onNodeWithText("Play").performSemanticsAction(SemanticsActions.RequestFocus).performKeyInput { pressKey(Key.DirectionDown) }
        compose.onNodeWithText("Episode One").assertIsFocused().performKeyInput { pressKey(Key.DirectionRight) }
        compose.onNodeWithText("Episode Two").assertIsFocused()
        compose.onNodeWithText("Second story").assertIsDisplayed()
        compose.onNodeWithText("Episode Two").performKeyInput { pressKey(Key.DirectionDown) }
        compose.onNodeWithText("Actor One").assertIsFocused().assertIsDisplayed()
        compose.onNodeWithText("Actor One").performKeyInput { pressKey(Key.DirectionUp) }
        compose.onNodeWithText("Episode One").assertIsFocused().assertIsDisplayed().performKeyInput { pressKey(Key.DirectionRight) }
        compose.onNodeWithText("Episode Two").assertIsFocused()
        compose.onNodeWithText("Second story").assertIsDisplayed()
    }

    @Test fun dpadEpisodeFocusShowsDescriptionAndRestoresShowOnExit() {
        val show = VideoShow("Show", "Show", "id", 2, listOf(1), "", overview = "Show story")
        val state = VideoState(items = listOf(episode("Episode One", "First story"), episode("Episode Two", "Second story")))
        compose.setContent { MaterialTheme { Box(Modifier.size(1280.dp, 720.dp)) {
            TvShowDetail(show, state, null, { "" }, {}, {}, { _, _ -> }, {}, {})
        } } }
        compose.onNodeWithText("Show story").assertIsDisplayed()
        compose.onNodeWithText("Episode One").performSemanticsAction(SemanticsActions.RequestFocus)
        compose.onNodeWithText("First story").assertIsDisplayed()
        compose.onNodeWithText("Episode One").performKeyInput { pressKey(Key.DirectionRight) }
        compose.onNodeWithText("Episode Two").assertIsFocused()
        compose.onNodeWithText("Second story").assertIsDisplayed()
        compose.onNodeWithText("Play").performSemanticsAction(SemanticsActions.RequestFocus)
        compose.onNodeWithText("Show story").assertIsDisplayed()
    }
}
