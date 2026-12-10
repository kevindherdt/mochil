package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoVersionChoice
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * The release chooser is a table: one row per copy, each a single line, eight of them inside the list at the size of a
 * television screen. Measured in dp from the composed tree, because the stacked cards it replaced drew ~130 dp per copy
 * and showed three.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-mdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class VideoVersionDialogLayoutTest {
    @get:Rule val compose = createComposeRule()

    private fun file(n: Int) = "Silo.S01E04.${if (n % 2 == 0) "2160p" else "1080p"}.WEB-DL.DDP5.1.H.265-GROUP$n.mkv"

    private fun copy(n: Int) = VideoPlaybackVersion(
        id = "v$n",
        label = file(n),
        height = if (n % 2 == 0) 2160 else 1080,
        sizeBytes = (4L + n) * 1_073_741_824L,
        details = listOf(
            "${if (n % 2 == 0) "2160p" else "1080p"} · WEB-DL · HDR10",
            "DDP · 5.1 · English · German",
            "Subtitles English, German",
            "${4 + n}.0 GB · 18.0 Mb/s",
            "Torrentio · RD · GROUP$n",
        ),
        url = "https://example.test/$n",
    )

    private val item = VideoItem("ep", "tv", "Episode Four", "Silo", 1, 4, 3000.0, "", "stream", "", 0.0, emptyList())

    private fun mount(count: Int, television: Boolean = true, extra: List<VideoPlaybackVersion> = emptyList()) {
        val choice = VideoVersionChoice(item, (1..count).map(::copy) + extra, selected = "v2")
        compose.setContent {
            MaterialTheme {
                Box(Modifier.size(960.dp, 540.dp)) { VideoVersionDialog(choice, television, {}, {}) }
            }
        }
        compose.waitForIdle()
    }

    private class Box4(val top: Float, val bottom: Float, val left: Float, val right: Float, val text: String, val size: Float, val lines: Int)

    private fun dp(px: Float) = px / compose.density.density

    private fun texts(): List<Box4> = compose
        .onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.Text), useUnmergedTree = true)
        .fetchSemanticsNodes()
        .mapNotNull { node ->
            val results = mutableListOf<TextLayoutResult>()
            node.config.getOrNull(SemanticsActions.GetTextLayoutResult)?.action?.invoke(results) ?: return@mapNotNull null
            val layout = results.firstOrNull() ?: return@mapNotNull null
            Box4(
                dp(node.boundsInRoot.top), dp(node.boundsInRoot.bottom), dp(node.boundsInRoot.left), dp(node.boundsInRoot.right),
                node.config[SemanticsProperties.Text].joinToString("") { it.text }, layout.layoutInput.style.fontSize.value, layout.lineCount,
            )
        }

    /** The row boxes: every clickable node that describes a copy. */
    private fun rowBounds(): List<Pair<Float, Float>> = compose
        .onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.ContentDescription), useUnmergedTree = false)
        .fetchSemanticsNodes()
        .filter { node -> node.config.getOrNull(SemanticsProperties.ContentDescription)?.firstOrNull()?.let { it.contains("Silo.S01E04") || it.contains("No copies") } == true }
        // Size and position, not boundsInRoot: that one is clipped to the scrolled window, so a row below it reads 0dp.
        .map { dp(it.positionInRoot.y) to dp(it.positionInRoot.y + it.size.height) }
        .sortedBy { it.first }

    @Test
    fun everyCopyIsOneRowNoTallerThan56dpAndEightFitTheList() {
        mount(10)
        val rows = rowBounds()
        assertEquals("one row per copy", 10, rows.size)
        rows.forEach { (top, bottom) ->
            assertTrue("a row is ${bottom - top}dp tall; one line of facts must stay within 52-56dp", bottom - top in 40f..56f)
        }
        val listTop = rows.first().first
        val listBottom = listTop + 416f
        val visible = rows.count { it.second <= listBottom + 0.5f }
        assertTrue("only $visible copies fit the list at 960x540dp, the card wants 8+", visible >= 8)
        assertTrue("ten copies must scroll, not grow the sheet past the list", rows.last().second > listBottom)
    }

    @Test
    fun theSheetIsNarrowerThanTwoThirdsOfTheScreenAndInsideIt() {
        mount(10)
        val all = texts()
        // The heading starts 16dp inside the sheet and the Source column ends 22dp inside it.
        val heading = all.first { it.text.startsWith("Versions") }
        val width = all.first { it.text == "Source" }.right - heading.left + 16f + 22f
        assertTrue("the sheet is ${width}dp wide; 640dp at most, and 66% of a 960dp screen is 634dp", width <= 640f)
        assertTrue("content runs off a 540dp screen: ${all.maxOf { it.bottom }}", all.maxOf { it.bottom } <= 540f)
    }

    @Test
    fun theHeaderNamesTheColumnsOnceAndTheHeadingIs18sp() {
        mount(10)
        val all = texts()
        listOf("Quality", "Size", "Audio", "Source").forEach { column ->
            assertEquals("column header $column is drawn once", 1, all.count { it.text == column })
        }
        val heading = all.first { it.text.startsWith("Versions") }
        assertEquals("sheet heading is 18sp", 18f, heading.size, 0.01f)
    }

    @Test
    fun aRowCarriesResolutionSizeLanguagesAndSourceOnOneLine() {
        mount(10)
        val all = texts()
        // The pill, the size, the chips and the source of the first copy all sit on one baseline band.
        val pill = all.first { it.text == "1080p" }
        val size = all.first { it.text == "5.0 GB" }
        val source = all.first { it.text.startsWith("Torrentio") }
        val chips = all.filter { it.text == "EN" && Math.abs(it.top - pill.top) < 12f }
        assertTrue("language chip missing on the first row", chips.isNotEmpty())
        listOf(size, source, chips.first()).forEach {
            assertTrue("${it.text} is not on the pill's line (${it.top}dp vs ${pill.top}dp)", Math.abs(it.top - pill.top) < 12f)
            assertEquals("${it.text} wrapped", 1, it.lines)
        }
        assertTrue("facts are 13dp or 12.5dp type, got ${size.size}", size.size in 12f..14f)
        assertTrue("DE chip missing", all.any { it.text == "DE" })
    }

    @Test
    fun theFileNameShowsOnTheFocusedRowOnlyAndNeverWraps() {
        mount(10)
        val names = texts().filter { it.text.startsWith("Silo.S01E04") }
        assertEquals("the file name is drawn under the focused row only", 1, names.size)
        assertEquals("the file name wrapped", 1, names.first().lines)
    }

    @Test
    fun aNoticeRowStaysOneLineWithAOneWordNote() {
        mount(3, extra = listOf(VideoPlaybackVersion(id = "", label = "No copies on this account", notice = "No copies on this account")))
        val rows = rowBounds()
        assertEquals(4, rows.size)
        rows.forEach { (top, bottom) -> assertTrue("row ${bottom - top}dp", bottom - top <= 56f) }
        assertEquals(1, texts().count { it.text == "Not playable" })
    }

    @Test
    fun aPhoneRowIs48dp() {
        mount(10, television = false)
        val rows = rowBounds()
        assertEquals(10, rows.size)
        rows.forEach { (top, bottom) -> assertEquals("phone row", 48f, bottom - top, 0.6f) }
    }
}
