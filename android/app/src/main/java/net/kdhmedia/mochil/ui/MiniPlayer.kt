package net.kdhmedia.mochil.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.draw.clip
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.clickable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.flow.StateFlow
import net.kdhmedia.mochil.playback.PlaybackDockState
import net.kdhmedia.mochil.playback.PlaybackTimelineState
import net.kdhmedia.mochil.ui.theme.LocalEInkPalette
import net.kdhmedia.mochil.ui.theme.MochilChrome

/** A drag of this many dp upward opens the player; shorter is a wobble of a tap. */
private val OpenDragDistance = 24.dp

/**
 * The bar owns the width: edge to edge, above the dock. Pause is the one big target (56dp, the accent circle the
 * full player uses), Stop-and-close is a plain 48dp button set 12dp clear of it so a thumb aimed at one does not land
 * on the other (closing discards the queue). The rest of the bar, text and all, opens the player, and says so with a
 * grab handle; a swipe up does the same. Reopening is the whole surface, not a third small button.
 */
@Composable
fun MiniPlayer(state: PlaybackDockState, timeline: StateFlow<PlaybackTimelineState>, onToggle: () -> Unit, onClose: () -> Unit, onExpand: () -> Unit, navigationInset: Boolean = true) {
    val track = state.current ?: return
    val openDistance = with(LocalDensity.current) { OpenDragDistance.toPx() }
    val expand by rememberUpdatedState(onExpand)
    // No shadow on e-ink: a raised surface over a panel of one grey is a smudge, not a layer.
    Surface(
        modifier = Modifier.fillMaxWidth().testTag("mini-player")
            .then(if (navigationInset) Modifier.navigationBarsPadding() else Modifier)
            .pointerInput(openDistance) {
                var dragged = 0f
                detectVerticalDragGestures(
                    onDragStart = { dragged = 0f },
                    onDragEnd = { if (dragged <= -openDistance) expand() },
                    onVerticalDrag = { _, delta -> dragged += delta },
                )
            }
            .clickable(onClickLabel = "Open player", role = Role.Button, onClick = onExpand),
        tonalElevation = if (LocalEInkPalette.current) 0.dp else 3.dp,
    ) {
        // 96dp, the design system's own player height (chrome.playerMiniHeight), so the bar is the same band on both
        // surfaces; the progress line is the first 4dp of it and the controls sit centred in what is left.
        Column(Modifier.fillMaxWidth().height(MochilChrome.playerMiniHeight)) {
            MobileMiniPlayerProgress(timeline)
            Box(
                Modifier.align(Alignment.CenterHorizontally).padding(top = 6.dp).size(width = 32.dp, height = 4.dp)
                    .clip(CircleShape).background(MaterialTheme.colorScheme.outlineVariant)
                    .semantics { contentDescription = "Drag up or tap to open the player" },
            )
            Row(
                Modifier.fillMaxWidth().weight(1f).padding(start = 20.dp, end = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Column(Modifier.weight(1f)) {
                    Text(track.title, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            track.artist.ifBlank { "Unknown artist" },
                            modifier = Modifier.weight(1f),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        MobileMiniPlayerClock(timeline)
                    }
                }
                val description = if (state.isPlaying) "Pause" else "Play"
                Box(
                    Modifier.size(56.dp).clip(CircleShape).background(MaterialTheme.colorScheme.primary)
                        .clickable(onClickLabel = description, role = Role.Button, onClick = onToggle)
                        .semantics { contentDescription = description },
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        if (state.isPlaying) Icons.Default.Pause else Icons.Default.PlayArrow,
                        contentDescription = null,
                        modifier = Modifier.size(32.dp), tint = MaterialTheme.colorScheme.onPrimary,
                    )
                }
                IconButton(onClick = onClose, modifier = Modifier.size(48.dp)) {
                    Icon(Icons.Default.Close, contentDescription = "Stop and close player")
                }
            }
        }
    }
}

@Composable
private fun MobileMiniPlayerProgress(timeline: StateFlow<PlaybackTimelineState>) {
    val state by timeline.collectAsStateWithLifecycle()
    LinearProgressIndicator(
        progress = { if (state.durationMs > 0) state.positionMs.toFloat() / state.durationMs else 0f },
        modifier = Modifier.fillMaxWidth(),
    )
}

@Composable
private fun MobileMiniPlayerClock(timeline: StateFlow<PlaybackTimelineState>) {
    val state by timeline.collectAsStateWithLifecycle()
    Text(
        "  ·  ${playbackClock(state.positionMs)} / ${playbackClock(state.durationMs)}",
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        maxLines = 1,
    )
}
