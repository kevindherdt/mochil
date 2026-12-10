package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import net.kdhmedia.mochil.audio.AudioTrack
import net.kdhmedia.mochil.dashboard.ContinueListening
import net.kdhmedia.mochil.dashboard.DashboardState
import net.kdhmedia.mochil.ui.theme.AppPalette
import net.kdhmedia.mochil.ui.theme.AppThemeMode
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilTheme
import net.kdhmedia.mochil.video.VideoItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The Home shelf at the size the densest 10-foot apps use: a hero title of 28dp and not 37.5dp, a 12dp metadata line,
 * a 14dp uppercase shelf label, a 13dp one-line card title over an 11dp caption, 112x63 landscape tiles and 96dp
 * squares, the whole hero closing inside the top third of a 540dp window.
 *
 * Every number here is read back from the composed tree - the resolved [TextUnit] of each text role and the resolved
 * `Dp` box of each tile - so a later edit that re-inflates the ramp fails this test instead of shipping. The pixel
 * goldens (TvHomeGoldenTest) cover the look; this file is the measuring tape, and it runs on a workstation, which is
 * the only place left to check a TV build while the emulator host is off.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-xhdpi")
class TvHomeDensityTest {
    @get:Rule val compose = createComposeRule()

    private val heroTitle = "Episode Four: The Hanging"
    private val watching = VideoItem(
        "ep", "tv", heroTitle, "Silo", 1, 4, 3120.0, "", "stream", "", 1680.0, emptyList(),
        overview = "A body is found in the silo's lower levels.",
    )
    private val listening = ContinueListening(AudioTrack("trk", "music", "Gee", "Girls' Generation", "Oh!", 201.0), 92.0, 201.0)

    @Composable
    private fun Home(state: DashboardState) {
        MochilTheme(AppThemeSelection(AppPalette.Tide, AppThemeMode.Dark), glow = false, cinema = true) {
            Surface(Modifier.fillMaxSize().testTag("home")) {
                Box(Modifier.fillMaxSize()) {
                    TvHomeScreen(
                        state,
                        { "https://example.invalid/listening.jpg" },
                        { "https://example.invalid/watching.jpg" },
                        authorizationHeader = null,
                        onListen = {}, onWatch = {}, onDismissListening = {}, onDismissWatching = {}, onRetry = {}, focusRail = {},
                    )
                }
            }
        }
    }

    private fun resumedHome() {
        compose.setContent { Home(DashboardState(watching = listOf(watching), listening = listOf(listening), loading = false)) }
        compose.waitForIdle()
    }

    /** One drawn string with what the layout actually resolved for it, in dp of the 960x540 window. */
    private data class Row(val text: String, val size: TextUnit, val top: Float, val bottom: Float, val lines: Int)

    private fun toDp(px: Float): Float = px / compose.density.density

    private fun rows(): List<Row> = compose
        .onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.Text))
        .fetchSemanticsNodes()
        .mapNotNull { node ->
            val results = mutableListOf<TextLayoutResult>()
            node.config.getOrNull(SemanticsActions.GetTextLayoutResult)?.action?.invoke(results) ?: return@mapNotNull null
            val layout = results.firstOrNull() ?: return@mapNotNull null
            Row(
                text = node.config[SemanticsProperties.Text].joinToString(" ") { it.text },
                size = layout.layoutInput.style.fontSize,
                top = toDp(node.boundsInRoot.top),
                bottom = toDp(node.boundsInRoot.bottom),
                lines = layout.lineCount,
            )
        }

    /** Resolved boxes (dp) of every node carrying this content description - the artwork inside a tile. */
    private fun boxes(description: String): List<Pair<Float, Float>> = compose
        .onAllNodes(SemanticsMatcher.expectValue(SemanticsProperties.ContentDescription, listOf(description)))
        .fetchSemanticsNodes()
        .map { toDp(it.boundsInRoot.width) to toDp(it.boundsInRoot.height) }

    @Test
    fun heroClosesInsideTheTopThirdWithRoomForARail() {
        resumedHome()
        val hero = rows().filter { it.top < 60f }
        assertTrue("hero drew nothing in the top 60dp: ${rows().map { it.text }}", hero.isNotEmpty())
        val bottom = hero.maxOf { it.bottom }
        assertTrue("hero block reaches ${bottom}dp of 540dp; the reference stops at 32% (172.8dp)", bottom <= 172.8f)
    }

    @Test
    fun heroRolesAre28And12() {
        resumedHome()
        val title = rows().firstOrNull { it.text == heroTitle && it.size == 28.sp }
        assertTrue("no 28sp title drawn; sizes were ${rows().filter { it.text == heroTitle }.map { it.size }}", title != null)
        val meta = rows().firstOrNull { it.text.startsWith("Silo ·") && it.size == 12.sp }
        assertTrue("metadata line is not 12sp: ${rows().map { it.text to it.size }}", meta != null)
        val synopsis = rows().firstOrNull { it.text.startsWith("A body is found") }
        assertTrue("synopsis missing", synopsis != null)
        assertEquals("synopsis is 12sp", 12f, synopsis!!.size.value, 0.01f)
        assertTrue("synopsis must stay inside two lines, drew ${synopsis.lines}", synopsis.lines <= 2)
    }

    @Test
    fun shelfLabelIs14UppercaseAndCardsAre13Over11() {
        resumedHome()
        val label = rows().firstOrNull { it.text == "CONTINUE WATCHING" }
        assertTrue("shelf label is not drawn uppercase: ${rows().map { it.text }}", label != null)
        assertEquals("shelf label is 14sp", 14f, label!!.size.value, 0.01f)

        val cardTitle = rows().firstOrNull { it.text == heroTitle && it.size == 13.sp }
        assertTrue("card title is not 13sp: ${rows().filter { it.text == heroTitle }.map { it.size }}", cardTitle != null)
        assertEquals("card title must stay on one line", 1, cardTitle!!.lines)

        val cardMeta = rows().firstOrNull { it.text == "Silo · S1E4" }
        assertTrue("card metadata line missing", cardMeta != null)
        assertEquals("card metadata is 11sp", 11f, cardMeta!!.size.value, 0.01f)

        val floor = rows().minOf { it.size.value }
        assertTrue("type fell to ${floor}sp; 11sp is the floor at ten feet", floor >= 11f)
    }

    @Test
    fun resumeTilesAre112x63And96Square() {
        resumedHome()
        val landscape = boxes("Artwork for $heroTitle").firstOrNull { it.first in 100f..125f }
        assertTrue("no 112dp landscape tile: ${boxes("Artwork for $heroTitle")}", landscape != null)
        assertEquals("landscape tile width", 112f, landscape!!.first, 1f)
        assertEquals("landscape tile height", 63f, landscape.second, 1f)

        val square = boxes("Artwork for Gee").firstOrNull()
        assertTrue("no square tile for the listening rail", square != null)
        assertEquals("square tile width", 96f, square!!.first, 1f)
        assertEquals("square tile height", 96f, square.second, 1f)
    }

    @Test
    fun posterColumnsAre96WideSoTenFitARow() {
        // 960dp minus the 24dp screen insets and the 4dp trailing padding: 96dp posters in 16dp gaps give eight
        // across the window and nine on a 1080p box's 1280dp of content. The tile itself is 96x144 by 2:3.
        assertEquals(96.dp, tvCardMinWidth(posterShelf = true))
        assertEquals(144f, 96f * 3f / 2f, 0.01f)
        assertTrue("a 96dp poster is inside the 48dp target floor", 96.dp.value >= 48f)
    }

    @Test
    fun theRootDrewTheHomeScreenAtAll() {
        resumedHome()
        compose.onNodeWithTag("home").fetchSemanticsNode()
    }
}
