package net.kdhmedia.bobobooks.ui

import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.AutoStories
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import androidx.compose.material.icons.outlined.Dashboard
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Headphones
import androidx.compose.material.icons.outlined.Mic
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material.icons.outlined.MusicNote
import androidx.compose.material.icons.outlined.Tv
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector

/** One icon and one strong colour per kind of library, the same on every screen and on the web, so a row says what it is at a glance. */
internal data class MediaKindStyle(val icon: ImageVector, val color: Color, val label: String)

internal fun mediaKindStyle(kind: String): MediaKindStyle = when (kind) {
    "lightnovels", "light-novels", "novels" -> MediaKindStyle(Icons.Outlined.AutoStories, Color(0xFFFF8FC0), "Light novel")
    "manga" -> MediaKindStyle(Icons.Outlined.Dashboard, Color(0xFFFFA45C), "Manga")
    "comics" -> MediaKindStyle(Icons.Outlined.ChatBubbleOutline, Color(0xFFFF7A7A), "Comic")
    "movies" -> MediaKindStyle(Icons.Outlined.Movie, Color(0xFFFFD666), "Movie")
    "tv" -> MediaKindStyle(Icons.Outlined.Tv, Color(0xFF6FDC9A), "TV show")
    "anime", "video" -> MediaKindStyle(Icons.Outlined.AutoAwesome, Color(0xFFB69CFB), "Anime")
    "music" -> MediaKindStyle(Icons.Outlined.MusicNote, Color(0xFF5CC8F2), "Music")
    "audiobooks" -> MediaKindStyle(Icons.Outlined.Headphones, Color(0xFF4FD1B8), "Audiobook")
    "podcasts" -> MediaKindStyle(Icons.Outlined.Mic, Color(0xFFC3E94A), "Podcast")
    "vault" -> MediaKindStyle(Icons.Outlined.Description, Color(0xFF9AA8BD), "Wiki")
    else -> MediaKindStyle(Icons.AutoMirrored.Outlined.MenuBook, Color(0xFF7FB2F7), "Book")
}
