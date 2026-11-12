package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import org.junit.Assert.assertTrue
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.performKeyInput
import androidx.compose.ui.test.pressKey
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import net.kdhmedia.bobobooks.video.VideoItem
import net.kdhmedia.bobobooks.video.VideoTitleDetails
import net.kdhmedia.bobobooks.video.VideoCastMember
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w800dp-h450dp")
class TvCompactDetailBehaviorTest {
    @get:Rule val compose = createComposeRule()
    @Test fun compactShowNavigatesFromEpisodeToCastAndBack() {
        val show = net.kdhmedia.bobobooks.video.VideoShow("Show", "Show", "show", 1, listOf(1), "", overview = "Story ".repeat(30))
        val episode = VideoItem("ep", "tv", "Episode One", "Show", 1, 1, 100.0, "", "stream", "", 0.0, emptyList())
        val state = net.kdhmedia.bobobooks.video.VideoState(libraryId = "tv", libraryKind = "tv", items = listOf(episode), details = mapOf("show:Show" to VideoTitleDetails(cast = listOf(VideoCastMember("Actor One", "Hero")))))
        compose.setContent { MaterialTheme { Box(Modifier.size(800.dp, 450.dp)) {
            TvShowDetail(show, state, null, { it }, {}, {}, { _, _ -> }, {}, {})
        } } }
        compose.onNodeWithText("Play").performSemanticsAction(SemanticsActions.RequestFocus).performKeyInput { pressKey(Key.DirectionDown) }
        compose.onNodeWithText("Episode One").assertIsFocused().assertIsDisplayed().performKeyInput { pressKey(Key.DirectionDown) }
        compose.onNodeWithText("Actor One").assertIsFocused().assertIsDisplayed().performKeyInput { pressKey(Key.DirectionUp) }
        compose.onNodeWithText("Episode One").assertIsFocused().assertIsDisplayed()
    }

    @Test fun compactMovieCanReachCastFromPlay() {
        val movie = VideoItem("id", "movies", "Movie", "", 0, 0, 0.0, "", "", "", 0.0, emptyList(), overview = "Story ".repeat(100))
        val details = VideoTitleDetails(cast = listOf(VideoCastMember("Actor One", "Hero")))
        compose.setContent { MaterialTheme { Box(Modifier.size(800.dp, 450.dp)) {
            TvMovieDetail(movie, null, "", "", {}, {}, details = details)
        } } }
        compose.onNodeWithText("Play").performSemanticsAction(SemanticsActions.RequestFocus).performKeyInput { pressKey(Key.DirectionDown) }
        compose.onNodeWithText("Actor One").assertIsFocused().assertIsDisplayed()
    }
    @Test fun longMovieDetailsKeepControlsVisibleOnCompactLargeFontScreen() {
        val movie = VideoItem(id = "1", libraryId = "movies", title = "An extremely long movie title ".repeat(5), show = "", season = 0, episode = 0, durationSeconds = 7000.0, resumeSeconds = 0.0, artworkPath = "", streamPath = "", hlsPath = "", subtitles = emptyList(), overview = "Long story ".repeat(100))
        val details = VideoTitleDetails(cast = List(10) { VideoCastMember("A lengthy performer name $it", "A lengthy character name") })
        var played = false
        var watched = false
        compose.setContent {
            CompositionLocalProvider(LocalDensity provides Density(1f, 1.6f)) {
                MaterialTheme { Box(Modifier.size(800.dp, 450.dp)) { TvMovieDetail(movie, null, "", "", { played = true }, { watched = it }, details = details) } }
            }
        }
        compose.onNodeWithText("Play").assertIsDisplayed()
        compose.onNodeWithText("Mark watched").assertIsDisplayed()
        val bounds = compose.onNodeWithText("Mark watched").getUnclippedBoundsInRoot()
        assertTrue("Control exceeds visible content: $bounds", bounds.bottom <= 354.dp)
        compose.onNodeWithText("Play").performSemanticsAction(SemanticsActions.RequestFocus).assertIsFocused().performKeyInput { pressKey(Key.Enter) }
        compose.onNodeWithText("Mark watched").performSemanticsAction(SemanticsActions.RequestFocus).assertIsFocused().performKeyInput { pressKey(Key.Enter) }
        compose.runOnIdle { assertTrue(played); assertTrue(watched) }
    }
}
