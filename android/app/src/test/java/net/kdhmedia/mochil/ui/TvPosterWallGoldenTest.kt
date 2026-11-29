package net.kdhmedia.mochil.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.testing.Goldens
import net.kdhmedia.mochil.ui.theme.AppPalette
import net.kdhmedia.mochil.ui.theme.AppThemeMode
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * The video poster wall as a 1080p television draws it: how many rows actually fit under the header, and how big one card
 * is. "The cards are still too big, especially vertically" is a claim about this frame, and the only way to answer it is to
 * look at the frame rather than at a constant.
 */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-xhdpi")
class TvPosterWallGoldenTest {
    @get:Rule val compose = createComposeRule()

    @Composable
    private fun Wall(cards: Int) {
        MochilTheme(AppThemeSelection(AppPalette.Tide, AppThemeMode.Dark), glow = false, cinema = true) {
            Column(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background).testTag("wall")) {
                // The header the library screen puts above the grid, so the rows are measured against the real space.
                Text(
                    "Movies",
                    style = MaterialTheme.typography.displaySmall,
                    modifier = Modifier.padding(start = 40.dp, end = 40.dp, top = 18.dp),
                )
                Box(Modifier.weight(1f)) {
                    TvMediaGrid(minColumnWidth = tvCardMinWidth(posterShelf = true)) {
                        items(cards, key = { "card-$it" }) { index ->
                            TvMediaCard(
                                title = "A Film With A Fairly Long Title ${index + 1}",
                                subtitle = "2024 · ${index + 1}h 52m",
                                artwork = "",
                                authorizationHeader = null,
                                ratio = TvArtworkRatio.Portrait,
                                onClick = {},
                                kind = "movies",
                            )
                        }
                    }
                }
            }
        }
    }

    @Test
    fun posterWallAt1080p() {
        compose.setContent { Wall(cards = 16) }
        Goldens.assertMatches(compose.onNodeWithTag("wall"), "tv-poster-wall-1080p")
    }
}

