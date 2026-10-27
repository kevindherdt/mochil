package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage
import coil3.network.NetworkHeaders
import coil3.network.httpHeaders
import coil3.request.ImageRequest

/** Shared artwork loader for server media that may require device authorization. */
@Composable
fun AuthenticatedArtwork(
    url: String,
    authorizationHeader: String?,
    title: String,
    modifier: Modifier = Modifier,
    cornerRadius: Dp = 10.dp,
    contentScale: ContentScale = ContentScale.Crop,
) {
    val context = LocalContext.current
    val model = remember(url, authorizationHeader) {
        val headers = NetworkHeaders.Builder().apply {
            if (authorizationHeader != null) set("Authorization", authorizationHeader)
        }.build()
        ImageRequest.Builder(context).data(url).httpHeaders(headers).build()
    }
    AsyncImage(
        model = model,
        contentDescription = "Artwork for $title",
        contentScale = contentScale,
        modifier = modifier.clip(RoundedCornerShape(cornerRadius)),
    )
}
