package net.kdhmedia.mochil.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import net.kdhmedia.mochil.video.VideoVersionChoice
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion

/**
 * The copies the server has for one title, in the order the server ranked them.
 *
 * One row per copy: the server's own label as the title, then the facts a person picks by. A notice row is shown with
 * its sentence and cannot be chosen — the server sends one when it found nothing, and offering it would start a player
 * on a link that does not exist. Nothing here sorts, filters or reshuffles: the rows arrive in the server's order and
 * are drawn in it, because that order is the person's formatter ranking.
 */
@Composable
internal fun VideoVersionDialog(
    choice: VideoVersionChoice,
    television: Boolean,
    onPick: (VideoPlaybackVersion) -> Unit,
    onDismiss: () -> Unit,
) {
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Surface(
            modifier = Modifier
                // A television has overscan, so the list keeps clear of the edges; a phone only needs a margin.
                .padding(horizontal = if (television) 64.dp else 20.dp, vertical = 24.dp)
                .widthIn(max = if (television) 760.dp else 520.dp),
            shape = RoundedCornerShape(20.dp),
            color = MaterialTheme.colorScheme.surface,
            tonalElevation = 3.dp,
        ) {
            Column(
                modifier = Modifier.padding(horizontal = 20.dp, vertical = 16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    text = if (choice.loading) "Versions" else "Versions (${choice.choices.size})",
                    style = MaterialTheme.typography.titleMedium,
                )
                when {
                    choice.loading -> Text(
                        text = "Asking the server for this title's versions…",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    choice.error.isNotBlank() -> Text(
                        text = choice.error,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    else -> VersionRows(choice, onPick)
                }
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                    TextButton(onClick = onDismiss) { Text("Close") }
                }
            }
        }
    }
}

@Composable
private fun VersionRows(choice: VideoVersionChoice, onPick: (VideoPlaybackVersion) -> Unit) {
    val rows = choice.versions
    val firstPick = remember(rows) { rows.indexOfFirst { it.playable } }
    val focus = remember { FocusRequester() }
    // Focus starts on the copy that would play — the remembered one, else the server's first — so a remote opens the
    // list on a usable row instead of on the heading, and the scroll follows the D-pad from there.
    LaunchedEffect(rows) { if (firstPick >= 0) runCatching { focus.requestFocus() } }
    LazyColumn(
        modifier = Modifier.fillMaxWidth().heightIn(max = 420.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        itemsIndexed(rows) { index, version ->
            val selected = version.playable && version.id == choice.selected
            val title = version.label.ifBlank { "Version ${index + 1}" }
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(MaterialTheme.colorScheme.surfaceVariant, RoundedCornerShape(14.dp))
                    .then(
                        if (selected) Modifier.border(2.dp, MaterialTheme.colorScheme.primary, RoundedCornerShape(14.dp))
                        else Modifier,
                    )
                    .clickable(
                        enabled = version.playable,
                        onClickLabel = if (version.playable) "Play $title" else null,
                    ) { onPick(version) }
                    .then(if (index == firstPick) Modifier.focusRequester(focus) else Modifier)
                    .semantics {
                        contentDescription = buildString {
                            append(title)
                            version.details.forEach { append(", ").append(it) }
                            if (selected) append(", playing")
                            if (!version.playable) append(", not playable")
                        }
                    }
                    .padding(horizontal = 14.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Text(
                    text = title,
                    style = MaterialTheme.typography.titleSmall,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    color = if (version.playable) MaterialTheme.colorScheme.onSurface
                    else MaterialTheme.colorScheme.onSurfaceVariant,
                )
                version.details.forEach { line ->
                    Text(
                        text = line,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                if (!version.playable) {
                    Text(
                        text = "Not playable",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
    }
}
