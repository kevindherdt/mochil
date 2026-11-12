package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.unit.dp
import net.kdhmedia.bobobooks.video.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w1280dp-h720dp")
class TvCastBehaviorTest {
    @get:Rule val compose = createComposeRule()
    private val details = VideoTitleDetails(cast = listOf(VideoCastMember("Actor One", "Hero"), VideoCastMember("Actor Two")))
    private val movie = VideoItem("id", "movies", "Movie", "", 0, 0, 0.0, "", "", "", 0.0, emptyList())

    @Test fun showDisplaysCast() {
        val show = VideoShow("Show", "Show", "id", 0, emptyList(), "")
        compose.setContent { MaterialTheme { Box(Modifier.size(1280.dp, 720.dp)) {
            TvShowDetail(show, VideoState(details = mapOf("show:Show" to details)), null, { "" }, {}, {}, { _, _ -> }, {}, {})
        } } }
        compose.onNodeWithText("Actor One as Hero", substring = true).assertIsDisplayed()
        compose.onNodeWithText("Actor Two", substring = true).assertIsDisplayed()
    }
    @Test fun movieDisplaysCast() {
        compose.setContent { MaterialTheme { Box(Modifier.size(1280.dp, 720.dp)) {
            TvMovieDetail(movie, null, "", "", {}, {}, details = details)
        } } }
        compose.onNodeWithText("Actor One as Hero", substring = true).assertIsDisplayed()
        compose.onNodeWithText("Actor Two", substring = true).assertIsDisplayed()
    }
}
