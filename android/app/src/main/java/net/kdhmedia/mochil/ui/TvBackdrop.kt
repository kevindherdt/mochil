package net.kdhmedia.mochil.ui

import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.MutableState
import androidx.compose.runtime.State
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.blur
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.ui.theme.LocalReduceMotion

/**
 * What the screen draws behind itself: [url] is the art the screen wants, [fallback] is what to draw instead when that
 * url cannot be loaded (a title's poster when its server has no backdrop for it).
 */
internal data class TvBackdropArt(val url: String = "", val fallback: String = "")

/** The art behind the whole screen, set by whichever screen has something focused; null outside the TV shell. */
internal val LocalTvBackdrop = staticCompositionLocalOf<MutableState<TvBackdropArt>?> { null }

/**
 * Shows [art] as the screen backdrop while this is composed, and clears it again when the screen goes away.
 *
 * A server that has no backdrop for a title answers 404 for it, and a hero then drew the bare gradient. [fallback]
 * names the art to draw in that case, so a title the server knows only by its poster still has a picture.
 */
@Composable
internal fun TvBackdropEffect(art: String, fallback: String = "") {
    val backdrop = LocalTvBackdrop.current
    DisposableEffect(art, fallback) {
        val mine = TvBackdropArt(art, fallback)
        backdrop?.value = mine
        onDispose { if (backdrop?.value == mine) backdrop.value = TvBackdropArt() }
    }
}

/** The url to draw: the wanted art, or its fallback once that art has failed to load (and a different one exists). */
internal fun tvBackdropShown(art: TvBackdropArt, failedUrl: String): String =
    if (art.url.isNotBlank() && art.url == failedUrl && art.fallback.isNotBlank() && art.fallback != art.url) art.fallback else art.url

/** A wide still fills the screen; a tall poster becomes a soft blurred glow with the sharp poster set into the upper right. */
@Composable
internal fun TvBackdropLayer(art: State<TvBackdropArt>, authorizationHeader: String?) {
    val background = MaterialTheme.colorScheme.background
    // Forgotten when the wanted art changes, so coming back to a title tries its backdrop again.
    var failedUrl by remember(art.value.url) { mutableStateOf("") }
    val shown = tvBackdropShown(art.value, failedUrl)
    Box(Modifier.fillMaxSize()) {
        // A 400ms full-screen dissolve restarted on every D-pad step never settles (and smears on
        // e-ink), so reduced motion swaps the artwork instantly.
        val label: @Composable (String) -> Unit = { url ->
            when {
                url.isBlank() -> TvAmbientGlow()
                tvIsPosterArtwork(url) -> Box(Modifier.fillMaxSize()) {
                    AuthenticatedArtwork(url, authorizationHeader, "", Modifier.fillMaxSize().blur(48.dp), cornerRadius = 0.dp, onFailed = { failedUrl = url })
                    AuthenticatedArtwork(url, authorizationHeader, "", Modifier.align(Alignment.TopEnd).padding(end = 96.dp, top = 40.dp).fillMaxHeight(.62f).aspectRatio(2f / 3f), cornerRadius = 8.dp, onFailed = { failedUrl = url })
                }
                // Frames and TMDB backdrops are wide and fill the screen; album and show covers only lend their colours as a soft glow.
                "video-artwork" in url || "backdrop=1" in url -> TvWideArtBlock(url, authorizationHeader, background) { failedUrl = url }
                else -> AuthenticatedArtwork(url, authorizationHeader, "", Modifier.fillMaxSize().blur(56.dp), cornerRadius = 0.dp, onFailed = { failedUrl = url })
            }
        }
        if (LocalReduceMotion.current) label(shown) else Crossfade(shown, animationSpec = tween(400), label = "tvBackdrop") { url -> label(url) }
        // Posters and covers still get the full-screen scrim; wide art carries its own fades (see TvWideArtBlock).
        if (shown.isNotBlank() && !tvIsWideArtwork(shown)) {
            Box(Modifier.fillMaxSize().background(background.copy(alpha = .3f)))
            Box(Modifier.fillMaxSize().background(Brush.horizontalGradient(0f to background.copy(alpha = .92f), .45f to background.copy(alpha = .5f), 1f to Color.Transparent)))
            Box(Modifier.fillMaxSize().background(Brush.verticalGradient(.3f to Color.Transparent, .8f to background.copy(alpha = .94f))))
        }
    }
}

internal fun tvIsWideArtwork(url: String): Boolean = !tvIsPosterArtwork(url) && ("video-artwork" in url || "backdrop=1" in url)

/**
 * Wide art sits in the upper right, like Plex: it dissolves into the dark on its left and bottom edges, leaving the left
 * and lower screen for text and rows. It used to hold 80% of the height (432dp of a 540dp screen, measured), which is a
 * full-screen photo rather than a billboard, so the first rail never appeared above the fold. The reference home stops
 * its billboard under the top third, so this holds 30% of the height (162dp of 540dp); with the title and metadata
 * block inside it the whole hero closes above 32%, and the fades still carry the art into the background.
 */
@Composable
private fun TvWideArtBlock(url: String, authorizationHeader: String?, background: Color, onFailed: () -> Unit) {
    Box(Modifier.fillMaxSize()) {
        Box(Modifier.align(Alignment.TopEnd).fillMaxWidth(.7f).fillMaxHeight(.30f)) {
            AuthenticatedArtwork(url, authorizationHeader, "", Modifier.fillMaxSize(), cornerRadius = 0.dp, onFailed = onFailed)
            Box(Modifier.fillMaxSize().background(Brush.horizontalGradient(0f to background, .38f to background.copy(alpha = .55f), .75f to Color.Transparent)))
            Box(Modifier.fillMaxSize().background(Brush.verticalGradient(.45f to Color.Transparent, 1f to background)))
        }
    }
}

/** Soft colour pools on the near-black screen for when nothing is focused or there is no art to borrow from. */
@Composable
private fun TvAmbientGlow() {
    val primary = MaterialTheme.colorScheme.primary
    val tertiary = MaterialTheme.colorScheme.tertiary
    Box(
        Modifier.fillMaxSize()
            .background(Brush.radialGradient(listOf(primary.copy(alpha = .30f), Color.Transparent), center = androidx.compose.ui.geometry.Offset(1500f, 120f), radius = 1100f))
            .background(Brush.radialGradient(listOf(tertiary.copy(alpha = .22f), Color.Transparent), center = androidx.compose.ui.geometry.Offset(200f, 1000f), radius = 1000f)),
    )
}
