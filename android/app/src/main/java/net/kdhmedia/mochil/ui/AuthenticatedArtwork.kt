package net.kdhmedia.mochil.ui

import android.content.Context
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage
import coil3.compose.AsyncImagePainter
import coil3.network.NetworkHeaders
import coil3.network.httpHeaders
import coil3.request.ImageRequest
import coil3.size.Size
import kotlinx.coroutines.delay

/** How often a failed artwork load is asked again, and the pause before each try. One 404 must not be hammered. */
private const val ARTWORK_RETRY_LIMIT = 2
private const val ARTWORK_RETRY_PAUSE_MS = 1_500L

/**
 * The one request for a server artwork URL, headers included. Shared so a screen that draws the same file twice asks
 * Coil for one bitmap instead of building a second request that decodes it again.
 */
internal fun authenticatedArtworkRequest(
    context: Context,
    url: String,
    authorizationHeader: String?,
    size: Size? = null,
): ImageRequest {
    val headers = NetworkHeaders.Builder().apply {
        if (authorizationHeader != null) set("Authorization", authorizationHeader)
    }.build()
    return ImageRequest.Builder(context)
        .data(url)
        .httpHeaders(headers)
        .apply { if (size != null) size(size) }
        .build()
}

/**
 * Shared artwork loader for server media that may require device authorization.
 *
 * A tile always keeps one shape: the image, a shimmer while it is on its way, and a plain tile with a small image glyph
 * when there is nothing to show. A failed fetch is asked again a couple of times before the glyph wins, because a row
 * opened while the network was down otherwise stays blank until the screen is left and entered again.
 */
@Composable
fun AuthenticatedArtwork(
    url: String,
    authorizationHeader: String?,
    title: String,
    modifier: Modifier = Modifier,
    cornerRadius: Dp = 10.dp,
    contentScale: ContentScale = ContentScale.Crop,
    onFailed: () -> Unit = {},
) {
    val context = LocalContext.current
    var attempt by remember(url) { mutableIntStateOf(0) }
    val model = remember(url, authorizationHeader, attempt) {
        authenticatedArtworkRequest(context, url, authorizationHeader)
    }
    var loaded by remember(model) { mutableStateOf(false) }
    var failed by remember(model) { mutableStateOf(false) }
    LaunchedEffect(model, failed) {
        if (failed && attempt < ARTWORK_RETRY_LIMIT) {
            delay(ARTWORK_RETRY_PAUSE_MS * (attempt + 1))
            attempt++
        }
    }
    val loading = url.isNotBlank() && !loaded && !failed
    val missing = url.isBlank() || failed
    Box(
        modifier
            .clip(RoundedCornerShape(cornerRadius))
            .then(if (loading) Modifier.shimmer() else Modifier.background(MaterialTheme.colorScheme.surfaceVariant)),
    ) {
        if (url.isNotBlank()) AsyncImage(
            model = model,
            contentDescription = "Artwork for $title",
            contentScale = contentScale,
            onState = { state ->
                when (state) {
                    is AsyncImagePainter.State.Success -> loaded = true
                    is AsyncImagePainter.State.Error -> { failed = true; onFailed() }
                    else -> Unit
                }
            },
            modifier = Modifier.fillMaxSize(),
        )
        if (missing) Icon(
            imageVector = Icons.Outlined.Image,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.55f),
            modifier = Modifier.align(Alignment.Center).size(28.dp),
        )
    }
}
