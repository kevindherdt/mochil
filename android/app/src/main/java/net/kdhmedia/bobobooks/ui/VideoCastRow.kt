package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Person
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage
import coil3.network.NetworkHeaders
import coil3.network.httpHeaders
import coil3.request.ImageRequest
import net.kdhmedia.bobobooks.video.VideoTitleDetails

/** Informational cast cards: focusable on TV, but not buttons without an actor destination. */
@Composable
internal fun VideoCastRow(details: VideoTitleDetails?, artwork: (String) -> String, auth: String?, television: Boolean = true) {
    val cast = details?.cast.orEmpty()
    if (cast.isEmpty()) return
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text("Cast", style = MaterialTheme.typography.titleSmall)
        LazyRow(contentPadding = PaddingValues(horizontal = 8.dp, vertical = 5.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            items(cast) { member ->
                var focused by remember { mutableStateOf(false) }
                Column(
                    Modifier.width(100.dp).then(if (television) Modifier.onFocusChanged { focused = it.isFocused }.semantics(mergeDescendants = true) {}.focusable() else Modifier),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    val url = member.portraitPath.takeIf(String::isNotBlank)?.let(artwork).orEmpty()
                    val context = LocalContext.current
                    val model = remember(url, auth) {
                        val headers = NetworkHeaders.Builder().apply { if (auth != null) set("Authorization", auth) }.build()
                        ImageRequest.Builder(context).data(url).httpHeaders(headers).build()
                    }
                    Box(Modifier.size(68.dp).then(if (television) Modifier.tvFocusVisual(focused, CircleShape, focusedScale = 1.03f) else Modifier).testTag("cast-focus-${member.name}")) {
                        Box(Modifier.fillMaxSize().testTag("cast-portrait-${member.name}").clip(CircleShape).background(MaterialTheme.colorScheme.surfaceVariant), contentAlignment = Alignment.Center) {
                            Icon(Icons.Default.Person, null, Modifier.size(40.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
                            if (url.isNotBlank()) AsyncImage(model, null, Modifier.fillMaxSize(), contentScale = ContentScale.Crop)
                        }
                    }
                    Text(member.name, style = MaterialTheme.typography.labelMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    if (member.character.isNotBlank()) Text(member.character, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
        }
    }
}