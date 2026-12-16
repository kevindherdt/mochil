package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performKeyInput
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.pressKey
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.audio.MusicState
import net.kdhmedia.mochil.catalogue.LibraryState
import net.kdhmedia.mochil.catalogue.LibrarySummary
import net.kdhmedia.mochil.dashboard.DashboardState
import net.kdhmedia.mochil.podcast.PodcastState
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilTheme
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoShelf
import net.kdhmedia.mochil.video.VideoShow
import net.kdhmedia.mochil.video.VideoState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-mdpi")
class TvAuditC12FocusTest {
    @get:Rule val compose = createComposeRule()

    private val library = LibrarySummary("tv", "TV", "tv", 1)
    private val artwork = TvLibraryArtwork({ "" }, { "" }, { "" }, { "" }, { "" }, { "" }, { "" }, { "" })

    private fun episode(id: String, season: Int = 1, title: String = "Episode One") =
        VideoItem(id, "tv", title, "Show", season, 1, 1440.0, "", "stream", "", 0.0, emptyList())

    private fun show(seasons: List<Int> = listOf(1)) =
        VideoShow("Show", "Show", "show-1", seasons.size, seasons, "", year = 2020)

    @Composable
    private fun LibraryScreen(video: VideoState, actions: TvLibraryActions = TvLibraryActions(TvNavigationActions({}, {}, {}, {}))) {
        TvLibraryScreen(
            LibraryState(selected = library, libraries = listOf(library), initialLoading = false),
            MusicState(), video, PodcastState(), null, artwork, actions, "", TvGridPositionStore(),
        )
    }

    @Test
    fun `a detail page does not expose the search control and does not crash the focus effect`() {
        val detail = VideoState(
            libraryId = "tv",
            libraryKind = "tv",
            selectedShow = show(),
            selectedSeason = 1,
            items = listOf(episode("e1")),
        )
        compose.setContent {
            MochilTheme(selection = AppThemeSelection(), cinema = true, glow = false) {
                val cluster = remember { TvTopRightClusterState() }
                val inputMode = LocalInputModeManager.current
                LaunchedEffect(Unit) { inputMode.requestInputMode(InputMode.Keyboard) }
                CompositionLocalProvider(LocalTvTopRightCluster provides cluster) {
                    Surface {
                        Box(Modifier.fillMaxSize()) {
                            TvContentFrame(showRail = true, playbackDockVisible = false) {
                                LibraryScreen(detail)
                            }
                            TvTopRightCluster(cluster, Modifier.align(Alignment.TopEnd))
                        }
                    }
                }
            }
        }
        compose.waitForIdle()
        compose.mainClock.advanceTimeBy(500)
        compose.waitForIdle()

        // On the buggy build the corner still offers Search while the detail is open and pressing it asks an
        // uncomposed text field for focus, which throws from the LaunchedEffect.
        val searchControls = compose.onAllNodesWithContentDescription("Search this library")
        if (searchControls.fetchSemanticsNodes().isNotEmpty()) {
            searchControls[0].performClick()
            compose.waitForIdle()
            compose.mainClock.advanceTimeBy(500)
            compose.waitForIdle()
        }

        assertTrue("the detail page still offers a Search corner control", compose.onAllNodesWithContentDescription("Search this library").fetchSemanticsNodes().isEmpty())
        assertTrue("the detail page opened a search field", compose.onAllNodesWithText("Search this library").fetchSemanticsNodes().isEmpty())
        assertTrue("the detail page was replaced by a broken search open", compose.onAllNodesWithContentDescription("Close search").fetchSemanticsNodes().isEmpty())
        compose.onNodeWithText("Episode One").assertIsDisplayed()
    }

    @Test
    fun `switching season keeps focus on the season pill instead of moving it to Play`() {
        val seriesShow = show(listOf(1, 2))
        var video by mutableStateOf(
            VideoState(
                libraryId = "tv",
                libraryKind = "tv",
                selectedShow = seriesShow,
                selectedSeason = 1,
                items = listOf(episode("e1", season = 1)),
            ),
        )
        compose.setContent {
            MochilTheme(selection = AppThemeSelection(), cinema = true, glow = false) {
                val inputMode = LocalInputModeManager.current
                var keyboard by remember { mutableStateOf(false) }
                LaunchedEffect(Unit) {
                    inputMode.requestInputMode(InputMode.Keyboard)
                    keyboard = true
                }
                Surface {
                    if (keyboard) Box(Modifier.fillMaxSize()) {
                        LibraryScreen(
                            video,
                            TvLibraryActions(
                                TvNavigationActions({}, {}, {}, {}),
                                video = TvVideoActions(
                                    selectSeason = { season ->
                                        video = video.copy(selectedSeason = season, loading = true, items = emptyList())
                                    },
                                ),
                            ),
                        )
                    }
                }
            }
        }
        compose.waitForIdle()
        compose.mainClock.advanceTimeBy(1000)
        compose.waitForIdle()

        compose.onNodeWithText("Season 2").performSemanticsAction(SemanticsActions.RequestFocus).assertIsFocused()
        compose.onNodeWithText("Season 2").performClick()
        compose.waitForIdle()
        compose.runOnIdle {
            video = video.copy(
                libraryId = "tv",
                libraryKind = "tv",
                selectedShow = seriesShow,
                selectedSeason = 2,
                loading = false,
                items = listOf(episode("e2", season = 2, title = "Episode Two")),
            )
        }
        compose.waitForIdle()
        compose.mainClock.advanceTimeBy(1000)
        compose.waitForIdle()

        compose.onNodeWithText("Season 2").assertIsFocused()
    }

    @Test
    fun `two shows with the same name get distinct lazy keys and focus identities`() {
        val shows = listOf(
            VideoShow("The Office", "s1", "s1", 1, listOf(1), ""),
            VideoShow("The Office", "s2", "s2", 1, listOf(1), ""),
        )
        val state = VideoState(libraryId = "tv", libraryKind = "tv", shows = shows)
        val positions = TvGridPositionStore()
        compose.setContent {
            MochilTheme(selection = AppThemeSelection(), cinema = true, glow = false) {
                Surface {
                    Box(Modifier.fillMaxSize()) {
                        TvVideoGrid(
                            state = state,
                            auth = null,
                            artwork = { "" },
                            onShow = {},
                            onVideo = {},
                            onSetWatched = { _, _ -> },
                            onMore = {},
                            onFocus = {},
                            positionKey = "show-route",
                            positions = positions,
                            onSeason = {},
                            onDetails = { _, _ -> },
                            onVersions = {},
                            openMovie = null,
                            onOpenMovie = {},
                        )
                    }
                }
            }
        }
        compose.waitForIdle()

        val cards = compose.onAllNodes(hasText("The Office") and hasClickAction())
        assertEquals("both same-named shows must render", 2, cards.fetchSemanticsNodes().size)
        assertEquals("video-show:s1", videoShowFocusKey(shows[0]))
        assertEquals("video-show:s2", videoShowFocusKey(shows[1]))
        assertTrue("same-named shows must not share a focus identity", videoShowFocusKey(shows[0]) != videoShowFocusKey(shows[1]))
    }

    @Test
    fun `home with only shelf rows focuses the first shelf card`() {
        val item = VideoItem("ep", "lib", "Heat", "", 0, 0, 3600.0, "", "stream", "", 0.0, emptyList())
        val shelf = VideoShelf("lib", "Movies", listOf(item))
        val state = DashboardState(loading = false)
        compose.setContent {
            MochilTheme(selection = AppThemeSelection(), cinema = true, glow = false) {
                val inputMode = LocalInputModeManager.current
                var keyboard by remember { mutableStateOf(false) }
                LaunchedEffect(Unit) {
                    inputMode.requestInputMode(InputMode.Keyboard)
                    keyboard = true
                }
                Surface {
                    if (keyboard) Box(Modifier.fillMaxSize()) {
                        TvHomeScreen(
                            state = state,
                            artworkUrl = { "" },
                            videoArtworkUrl = { "https://example.invalid/art.jpg" },
                            authorizationHeader = null,
                            onListen = {},
                            onWatch = {},
                            onDismissListening = {},
                            onDismissWatching = {},
                            onRetry = {},
                            focusRail = {},
                            shelves = listOf(shelf),
                        )
                    }
                }
            }
        }
        compose.waitForIdle()
        compose.mainClock.advanceTimeBy(500)
        compose.waitForIdle()

        compose.onNode(hasClickAction() and androidx.compose.ui.test.hasContentDescription("Artwork for Heat")).assertIsFocused()
    }
}
