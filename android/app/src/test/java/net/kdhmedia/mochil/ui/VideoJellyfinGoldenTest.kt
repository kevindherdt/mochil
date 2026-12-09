package net.kdhmedia.mochil.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.width
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.jellyfin.JellyfinConnection
import net.kdhmedia.mochil.jellyfin.jellyfinItem
import net.kdhmedia.mochil.testing.Goldens
import net.kdhmedia.mochil.ui.theme.AppPalette
import net.kdhmedia.mochil.ui.theme.AppThemeMode
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilTheme
import net.kdhmedia.mochil.video.VideoItem
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * A Jellyfin film beside the Mochil film it stands in for.
 *
 * The point of the pose: whatever a library is served by, the tile the user sees is the same tile. A Jellyfin item is
 * mapped onto [VideoItem] and drawn by the same [VideoCard], so a difference in this golden is a difference in the
 * mapping, not in a second card built for Jellyfin.
 */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h844dp-xxhdpi")
class VideoJellyfinGoldenTest {
    @get:Rule val compose = createComposeRule()

    private val connection = JellyfinConnection(
        id = "abc",
        name = "jelly.example",
        serverUrl = "https://jelly.example",
        userId = "user-1",
        deviceId = "device-1",
        accessToken = "token-1",
    )

    /** The same film twice: once as Jellyfin sends it, once as the Mochil server sends it. */
    private fun jellyfinFilm(): VideoItem = jellyfinItem(
        JSONObject(
            """
            {"Id":"m1","Name":"Blade Runner","Type":"Movie","RunTimeTicks":70800000000,"ProductionYear":1982,
             "ImageTags":{"Primary":"tag1"},"UserData":{"PlaybackPositionTicks":2480000000,"Played":false},
             "MediaSources":[{"MediaStreams":[{"Type":"Video","Height":1080}]}]}
            """.trimIndent(),
        ),
        connection,
        "jellyfin:abc:v1",
    )

    private fun mochilFilm(): VideoItem = VideoItem(
        id = "m1",
        libraryId = "jellyfin:abc:v1",
        title = "Blade Runner",
        show = "",
        season = 0,
        episode = 0,
        durationSeconds = 7080.0,
        artworkPath = "",
        streamPath = "https://jelly.example/Videos/m1/stream",
        hlsPath = "",
        resumeSeconds = 248.0,
        subtitles = emptyList(),
        year = 1982,
        videoHeight = 1080,
        directPlay = true,
    )

    @Composable
    private fun Host(content: @Composable () -> Unit) {
        MochilTheme(AppThemeSelection(AppPalette.Tide, AppThemeMode.Dark), glow = false) {
            Surface(Modifier.width(390.dp).testTag("host"), color = MaterialTheme.colorScheme.background) {
                Row(
                    Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) { content() }
            }
        }
    }

    @Composable
    private fun Cell(item: VideoItem) {
        Box(Modifier.width(171.dp)) {
            VideoCard(
                art = { Box(it.fillMaxSize().background(MaterialTheme.colorScheme.surfaceVariant)) },
                aspect = 2f / 3f,
                title = item.title,
                caption = item.caption(),
                formatLabel = videoFormatLabel(item.videoHeight, item.directPlay),
            )
        }
    }

    @Test
    fun `a jellyfin film draws the same card as a mochil film`() {
        // The chrome is the caption and the format strip: a mapped item has to produce the same words a Mochil item
        // produces, otherwise the tile reads differently for the same film depending on which server holds it.
        assertEquals(mochilFilm().caption(), jellyfinFilm().caption())
        assertEquals(
            videoFormatLabel(mochilFilm().videoHeight, mochilFilm().directPlay),
            videoFormatLabel(jellyfinFilm().videoHeight, jellyfinFilm().directPlay),
        )
        compose.setContent {
            Host {
                Cell(jellyfinFilm())
                Cell(mochilFilm())
            }
        }
        Goldens.assertMatches(compose.onNodeWithTag("host"), "cards-video-jellyfin-vs-mochil")
    }
}
