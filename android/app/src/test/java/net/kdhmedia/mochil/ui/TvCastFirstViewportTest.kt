package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Surface
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.ui.theme.AppPalette
import net.kdhmedia.mochil.ui.theme.AppThemeMode
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilTheme
import net.kdhmedia.mochil.video.*
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * The cast on a TV detail page, at the 960x540 dp window the emulator's 3840x2160 @ 640 dpi screen presents. Native
 * graphics so text is measured with real fonts: a name that does not fit comes back ellipsized.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-mdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class TvCastFirstViewportTest {
    @get:Rule val compose = createComposeRule()
    private val names = listOf("Nobunaga Shimazaki", "Akio Otsuka", "Hiroki Tochi", "Kenjiro Tsuda", "Mamoru Miyano")
    private val details = VideoTitleDetails(
        genres = listOf("Animation", "Action"), runtimeMinutes = 24,
        cast = names.map { VideoCastMember(it, "Voice of ${it.substringBefore(' ')}") },
    )
    private val movie = VideoItem("m", "movies", "The Witch: Part 1", "", 0, 0, 7200.0, "", "stream", "", 0.0, emptyList(),
        overview = "A girl who escaped from a secret research facility lives a quiet life on a farm until a pair of strangers arrive.\nA second line of story.\nA third line of story, long enough to wrap around once the width runs out on a television screen.\nA fourth line.")
    private val episode = VideoItem("ep", "tv", "Episode One", "Baki", 1, 1, 1440.0, "", "stream", "", 0.0, emptyList(), overview = "A story.")
    private val show = VideoShow("Baki Hanma", "Baki Hanma", "id", 1, listOf(1), "A story.")

    private fun themed(content: @androidx.compose.runtime.Composable () -> Unit) = compose.setContent {
        MochilTheme(selection = AppThemeSelection(AppPalette.Tide, AppThemeMode.Dark), glow = false, cinema = true) {
            Surface { Box(Modifier.size(960.dp, 540.dp)) { content() } }
        }
    }

    private fun assertCastReadable(root: androidx.compose.ui.unit.DpRect? = null) {
        val screen = compose.onRoot().getUnclippedBoundsInRoot()
        val heading = compose.onNodeWithText("Cast").getUnclippedBoundsInRoot()
        assertTrue("Cast heading below the fold: $heading", heading.bottom <= screen.bottom)
        var full = 0
        for (name in names) {
            val node = compose.onNodeWithText(name, useUnmergedTree = true)
            val bounds = node.getUnclippedBoundsInRoot()
            assertTrue("$name portrait/label top ${bounds.top} below fold ${screen.bottom}", bounds.top < screen.bottom)
            val results = mutableListOf<TextLayoutResult>()
            node.fetchSemanticsNode().config[SemanticsActions.GetTextLayoutResult].action?.invoke(results)
            // didOverflowWidth is true for any wrap-content text narrower than its paragraph, so ask about the ellipsis instead.
            val layout = results.firstOrNull()
            val overflow = layout == null || layout.lineCount != 1 || layout.isLineEllipsized(0)
            if (!overflow && bounds.right <= screen.right) full++
            if (!overflow) assertTrue("$name is $bounds wide, ${bounds.right - bounds.left}", bounds.right - bounds.left >= 60.dp)
        }
        // At 960 dp wide, at least four names fit on screen and each is drawn whole.
        assertTrue("only $full names drawn whole", full >= 4)
    }

    @Test fun movieCastIsInTheFirstViewportWithWholeNames() {
        themed { TvMovieDetail(movie, null, "", "", {}, {}, details = details) }
        assertCastReadable()
    }

    @Test fun showCastIsInTheFirstViewportWithWholeNames() {
        themed {
            TvShowDetail(show, VideoState(items = listOf(episode), selectedSeason = 1, details = mapOf("show:Baki Hanma" to details)), null, { "" }, {}, {}, { _, _ -> }, {}, {})
        }
        assertCastReadable()
    }

    @Test fun columnWidthFollowsTheLongestName() {
        assertEquals(168.dp, tvCastColumnWidth(300.dp, 0.dp, 100.dp))
        assertEquals(100.dp, tvCastColumnWidth(40.dp, 30.dp, 100.dp))
        assertEquals(124.dp, tvCastColumnWidth(120.dp, 90.dp, 100.dp))
    }
}
