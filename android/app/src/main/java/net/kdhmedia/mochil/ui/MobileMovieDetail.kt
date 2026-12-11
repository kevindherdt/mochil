package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoTitleDetails
import net.kdhmedia.mochil.video.VideoVersionChoice
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion

/**
 * The phone's page for one film: poster, facts, overview, Play/Resume, and Versions when the source lists copies.
 *
 * Shared by the library grid and the poster-row page, which both open a film into this same page. [details] arrives
 * from whoever asked the server for them, so the page does not care which of the two screens that was.
 */
@Composable
internal fun MobileMovieDetail(
    movie: VideoItem,
    details: VideoTitleDetails?,
    versionsAvailable: Boolean,
    artworkUrl: (String) -> String,
    authorizationHeader: String?,
    onBack: () -> Unit,
    onPlay: (VideoItem) -> Unit,
    onVersions: (VideoItem) -> Unit,
) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back to movies") }
            Text(movie.displayTitle, style = MaterialTheme.typography.titleLarge)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(16.dp), verticalAlignment = Alignment.Top) {
            AuthenticatedArtwork(movie.artworkPath.takeIf(String::isNotBlank)?.let(artworkUrl).orEmpty(), authorizationHeader, movie.displayTitle, Modifier.width(110.dp).aspectRatio(2f / 3f))
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                val facts = tvFactsLine(movie.year, details).ifBlank { tvMovieMeta(movie) }
                if (facts.isNotBlank()) Text(facts, style = MaterialTheme.typography.bodyMedium)
                details?.certification?.takeIf(String::isNotBlank)?.let { Text(it, style = MaterialTheme.typography.labelMedium) }
                tvScoreLabel(details)?.let { Text("$it TMDB", style = MaterialTheme.typography.bodyMedium) }
            }
        }
        if (movie.overview.isNotBlank()) Text(movie.overview)
        Button(onClick = { onPlay(movie) }, enabled = movie.playable) { Text(if (movie.resumeSeconds > 0 && !movie.finished) "Resume" else "Play") }
        // Only a library that asks the server for a title's copies over the network has more than one, so the button
        // appears there and nowhere else instead of opening a list that would always be empty.
        if (versionsAvailable) {
            OutlinedButton(onClick = { onVersions(movie) }) { Text("Versions") }
        }
        VideoCastRow(details, artworkUrl, authorizationHeader, television = false)
    }
}

/** The version chooser as the phone draws it, with the person's remembered list/table view. */
@Composable
internal fun VersionChoiceDialog(
    choice: VideoVersionChoice,
    onPick: (VideoPlaybackVersion) -> Unit,
    onDismiss: () -> Unit,
) {
    val context = LocalContext.current
    val versionStore = remember { VersionViewStore(context) }
    var versionView by remember { mutableStateOf(versionStore.read()) }
    VideoVersionDialog(
        choice = choice,
        television = false,
        onPick = onPick,
        onDismiss = onDismiss,
        view = versionView,
        onView = { versionView = it; versionStore.write(it) },
    )
}
