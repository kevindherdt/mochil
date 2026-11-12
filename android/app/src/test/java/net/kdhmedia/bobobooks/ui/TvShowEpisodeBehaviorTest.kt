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

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w1280dp-h720dp")
class TvShowEpisodeBehaviorTest {
    @get:Rule val compose = createComposeRule()
    private fun episode(id: String, description: String) = VideoItem(id, "tv", id, "Show", 1, 1, 0.0, "", "", "", 0.0, emptyList(), overview = description)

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
