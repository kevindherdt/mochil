package net.kdhmedia.mochil.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.DpRect
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.audio.MusicState
import net.kdhmedia.mochil.catalogue.LibraryState
import net.kdhmedia.mochil.catalogue.LibrarySummary
import net.kdhmedia.mochil.podcast.PodcastState
import net.kdhmedia.mochil.testing.Goldens
import net.kdhmedia.mochil.ui.theme.AppPalette
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilTheme
import net.kdhmedia.mochil.video.VideoState
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode
import java.io.File

/**
 * The corner of a TV screen is one row with one owner.
 *
 * It was not: the clock placed itself from its own overscan offset and the library put its search button at the end of
 * its own header, so on a 4K panel both claimed x 3475..3636 and the magnifier's handle was drawn over the clock's "5".
 * These tests measure the two claims instead of trusting the offsets.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-mdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class TvTopRightChromeTest {
    @get:Rule val compose = createComposeRule()

    private val clockDigits = ":"

    /** The frame as `TvConnectedApp` builds it: the cluster is a sibling that composites after the route's content. */
    @Composable private fun Frame(content: @Composable () -> Unit) {
        MochilTheme(selection = AppThemeSelection(), cinema = true, glow = false) {
            val cluster = remember { TvTopRightClusterState() }
            val inputMode = LocalInputModeManager.current
            CompositionLocalProvider(LocalTvTopRightCluster provides cluster) {
                LaunchedEffect(Unit) { inputMode.requestInputMode(InputMode.Keyboard) }
                Surface {
                    Box(Modifier.fillMaxSize()) {
                        TvContentFrame(showRail = true, playbackDockVisible = false) { content() }
                        TvTopRightCluster(cluster, Modifier.align(Alignment.TopEnd))
                    }
                }
            }
        }
    }

    @Composable private fun Library(kind: String) {
        val lib = LibrarySummary(kind, "Library", kind, 1)
        TvLibraryScreen(
            LibraryState(selected = lib, libraries = listOf(lib), initialLoading = false),
            MusicState(), VideoState(libraryId = kind, libraryKind = kind), PodcastState(), null,
            TvLibraryArtwork({ "" }, { "" }, { "" }, { "" }, { "" }, { "" }, { "" }, { "" }),
            TvLibraryActions(TvNavigationActions({}, {}, {}, {})),
            "", TvGridPositionStore(),
        )
    }

    private fun band(): DpRect = compose.onNodeWithTag(TvTopRightClusterTag).getUnclippedBoundsInRoot()

    private fun bounds(description: String): DpRect = compose.onNodeWithContentDescription(description).getUnclippedBoundsInRoot()

    private fun clockBounds(): DpRect = compose
        .onNode(hasText(clockDigits, substring = true) and hasAnyAncestor(hasTestTag(TvTopRightClusterTag)))
        .getUnclippedBoundsInRoot()

    private fun assertInside(bounds: DpRect, area: DpRect, what: String) {
        assertTrue("$what escapes the corner cluster: $bounds in $area", bounds.left >= area.left && bounds.right <= area.right)
    }

    private fun assertClear(left: Dp, right: Dp, what: String) {
        assertTrue("$what: ${left}dp is not ${TvChromeGap}dp short of ${right}dp", left + TvChromeGap <= right)
    }

    private fun shot(name: String) {
        val dir = File("build/reports/tv-layout").apply { mkdirs() }
        File(dir, "$name.png").outputStream().use {
            compose.onRoot().captureToImage().asAndroidBitmap().compress(android.graphics.Bitmap.CompressFormat.PNG, 100, it)
        }
    }

    @Test
    fun theClockAndTheLibrarySearchButtonKeepTheirDistance() {
        compose.setContent { Frame { Library("movies") } }
        compose.waitForIdle()
        val panel = compose.onRoot().getUnclippedBoundsInRoot()
        val cluster = band()
        val search = bounds("Search this library")
        val time = clockBounds()

        assertInside(search, cluster, "the search button")
        assertInside(time, cluster, "the clock")
        assertClear(search.right, time.left, "the search button and the clock overlap")
        assertTrue("the clock runs into the ${TvSafeMargin} safe margin: $time of $panel", time.right <= panel.right - TvSafeMargin + 1.dp)
        assertTrue("the clock sits above the ${TvChromeTopMargin} top margin: $time", time.top >= TvChromeTopMargin - 1.dp)
        val searchWidth = search.right - search.left
        val searchHeight = search.bottom - search.top
        assertTrue("the search button is not a ${TvChromeTarget} target: $search", searchWidth >= TvChromeTarget - 1.dp && searchHeight >= TvChromeTarget - 1.dp)
        compose.onAllNodesWithTag(TvTopRightClusterTag).assertCountEquals(1)
        shot("tv-corner-movies")
    }

    @Test
    fun aBrowseModePickerJoinsTheSameRowWithoutCrowdingAnything() {
        compose.setContent { Frame { Library("music") } }
        compose.waitForIdle()
        val cluster = band()
        val picker = compose.onNode(hasContentDescription("Browse mode", substring = true)).getUnclippedBoundsInRoot()
        val search = bounds("Search this library")
        val time = clockBounds()

        assertInside(picker, cluster, "the browse-mode picker")
        assertInside(search, cluster, "the search button")
        assertInside(time, cluster, "the clock")
        assertClear(picker.right, search.left, "the picker and the search button overlap")
        assertClear(search.right, time.left, "the search button and the clock overlap")
        assertTrue("the picker is not on the clock's row: $picker / $time", picker.top <= time.bottom && picker.bottom >= time.top)
        shot("tv-corner-music")
    }

    @Test
    fun everyThemeFamilyChipStaysInsideTheSettingPane() {
        // The Appearance group's pane on a 960dp panel, once the categories column and both paddings are taken out.
        val paneWidth = 658.dp
        compose.setContent {
            MochilTheme(selection = AppThemeSelection(), cinema = true, glow = false) {
                Surface {
                    Box(Modifier.fillMaxSize().padding(start = TvSafeMargin, top = TvChromeTopMargin)) {
                        Column(Modifier.width(paneWidth).testTag(PaneTag)) {
                            TvSettingsChoiceRail(
                                choices = AppPalette.entries,
                                selected = { it == AppPalette.entries.first() },
                                label = AppPalette::label,
                                key = AppPalette::name,
                                onSelect = {},
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                }
            }
        }
        compose.waitForIdle()
        val pane = compose.onNodeWithTag(PaneTag).getUnclippedBoundsInRoot()
        val rows = mutableListOf<Dp>()
        AppPalette.entries.forEach { palette ->
            val chip = compose.onNode(hasText(palette.label)).getUnclippedBoundsInRoot()
            assertTrue(
                "the ${palette.label} chip is outside the pane: $chip in $pane",
                chip.left >= pane.left - 1.dp && chip.right <= pane.right + 1.dp,
            )
            if (rows.none { kotlin.math.abs(it.value - chip.top.value) < 1f }) rows += chip.top
        }
        assertTrue("the theme family did not wrap: ${rows.size} rows for ${AppPalette.entries.size} chips", rows.size >= 2)
        shot("tv-settings-theme-family")
    }

    @Test
    fun theCornerRowRecordsWhatItLooksLike() {
        // The shipped clock reads the wall clock, so the golden supplies a fixed reading and the row is recorded around
        // it: the margins, the 16dp gaps, the 40dp slots and the order the frame lays them out in.
        val state = TvTopRightClusterState()
        compose.setContent {
            MochilTheme(selection = AppThemeSelection(), cinema = true, glow = false) {
                CompositionLocalProvider(LocalTvTopRightCluster provides state) {
                    Box(Modifier.size(440.dp, 160.dp).background(MaterialTheme.colorScheme.background).testTag(HostTag)) {
                        TvTopRightControls(
                            TvCornerControl("browse-mode") { TvIconButton(Icons.Default.Menu, "Browse mode", {}) },
                            TvCornerControl("search") { TvIconButton(Icons.Default.Search, "Search this library", {}) },
                        )
                        TvTopRightCluster(
                            state,
                            Modifier.align(Alignment.TopEnd),
                            clock = {
                                Text(
                                    "01:57",
                                    style = MaterialTheme.typography.labelLarge,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            },
                        )
                    }
                }
            }
        }
        compose.waitForIdle()
        Goldens.assertMatches(compose.onNodeWithTag(HostTag), "tv-corner-cluster-cinema")
    }

    private companion object {
        const val PaneTag = "tv-settings-pane"
        const val HostTag = "tv-corner-host"
    }
}
