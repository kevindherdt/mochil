package net.kdhmedia.mochil.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import net.kdhmedia.mochil.ui.theme.MochilFontSize
import net.kdhmedia.mochil.video.VideoVersionChoice
import net.kdhmedia.mochil.video.movedVersionRow
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion

/** One copy is one row of this height, so ten releases scan as a table instead of a stack of cards. */
internal fun versionRowHeight(television: Boolean) = if (television) 52.dp else 48.dp

/**
 * The list stops growing here and scrolls. A television shows eight whole 52 dp rows (416 dp); a phone's 48 dp rows
 * fit eight in 400 dp. The heading, header and Close button come on top, inside a 540 dp screen.
 */
internal fun versionListMaxHeight(television: Boolean) = if (television) 416.dp else 400.dp
internal val VersionSheetMaxWidthTv = 640.dp

/**
 * The copies the server has for one title, in the order the server ranked them.
 *
 * One row per copy, a single line of facts under a column header: resolution, size, languages, source. The server's
 * own label (the file name) shows on a second line only under the remote's focus, so the line a person scans stays
 * the same height on every row. A notice row is shown with
 * its sentence and cannot be chosen — the server sends one when it found nothing, and offering it would start a player
 * on a link that does not exist. The rows are arranged by [arrangeVersions] for [view]: the default only lifts copies
 * known to start at once and otherwise keeps the server's order, because that order is the person's formatter ranking.
 * A phone passes [onView] and gets the controls to filter by picture size, hide uncached copies and re-order; a
 * television passes none and sees the ranked list alone.
 */
@Composable
internal fun VideoVersionDialog(
    choice: VideoVersionChoice,
    television: Boolean,
    onPick: (VideoPlaybackVersion) -> Unit,
    onDismiss: () -> Unit,
    view: VersionView = VersionView.Television,
    onView: ((VersionView) -> Unit)? = null,
    onRetry: (() -> Unit)? = null,
) {
    val arranged = remember(choice.versions, view) { arrangeVersions(choice.versions, view) }
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Surface(
            modifier = Modifier
                // A television has overscan, so the list keeps clear of the edges; a phone only needs a margin.
                .padding(horizontal = if (television) 64.dp else 20.dp, vertical = if (television) 16.dp else 24.dp)
                .widthIn(max = if (television) VersionSheetMaxWidthTv else 520.dp),
            shape = RoundedCornerShape(20.dp),
            color = MaterialTheme.colorScheme.surface,
            tonalElevation = 3.dp,
        ) {
            Column(
                modifier = Modifier.padding(horizontal = 12.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Text(
                    text = when {
                        choice.loading -> "Versions"
                        arranged.shown == arranged.total -> "Versions (${arranged.total})"
                        else -> "Versions (${arranged.shown} of ${arranged.total})"
                    },
                    style = MaterialTheme.typography.titleMedium.copy(fontSize = MochilFontSize.s18),
                    modifier = Modifier.padding(horizontal = 4.dp),
                )
                when {
                    choice.loading -> Text(
                        text = "Asking the server for this title's versions…",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    choice.error.isNotBlank() -> {
                        Text(
                            text = choice.error,
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        if (onRetry != null) TextButton(onClick = onRetry) { Text("Retry") }
                    }
                    // Only notice rows: say why in the server's words and offer another try, instead of a bare greyed row.
                    arranged.total == 0 && onView != null -> {
                        val reason = arranged.notices.joinToString("\n").ifBlank { "No versions were listed for this title." }
                        Text(
                            text = reason,
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        if (onRetry != null) TextButton(onClick = onRetry) { Text("Retry") }
                    }
                    else -> {
                        if (onView != null) VersionControls(view, arranged.hiddenUncached, onView)
                        if (arranged.capNote.isNotEmpty()) {
                            Text(
                                text = "Showing ${arranged.capNote}",
                                modifier = Modifier.padding(horizontal = 4.dp),
                                style = MaterialTheme.typography.labelSmall.copy(fontSize = MochilFontSize.s12),
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        VersionRows(choice, arranged.rows, television, onPick, Modifier.weight(1f, fill = false))
                    }
                }
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                    TextButton(onClick = onDismiss) { Text("Close") }
                }
            }
        }
    }
}

/** Column widths shared by the header and every row, so the eye can run down a column. */
private class VersionColumns(television: Boolean) {
    val mark = 20.dp
    val quality = if (television) 124.dp else 56.dp
    val size = if (television) 68.dp else 60.dp
    val audio = if (television) 150.dp else 84.dp
}

@Composable
private fun VersionRows(
    choice: VideoVersionChoice,
    rows: List<VideoPlaybackVersion>,
    television: Boolean,
    onPick: (VideoPlaybackVersion) -> Unit,
    modifier: Modifier = Modifier,
) {
    val firstPick = remember(rows) { rows.indexOfFirst { it.playable } }
    val requesters = remember(rows.size) { List(rows.size) { FocusRequester() } }
    // The row the remote is on. Focus and the scroll follow this index instead of the platform's focus search: inside
    // a dialog over a television screen that search wandered out of the list, which closed the chooser on the way down.
    var active by remember(rows) { mutableIntStateOf(firstPick.coerceAtLeast(0).coerceAtMost(rows.lastIndex.coerceAtLeast(0))) }
    val shape = RoundedCornerShape(10.dp)
    val columns = remember(television) { VersionColumns(television) }
    // Focus starts on the copy that would play — the remembered one, else the server's first — so a remote opens the
    // list on a usable row instead of on the heading, and the scroll follows the D-pad from there.
    LaunchedEffect(rows) { if (firstPick >= 0) runCatching { requesters.getOrNull(firstPick)?.requestFocus() } }
    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(2.dp)) {
        VersionHeader(columns)
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(max = versionListMaxHeight(television))
                .verticalScroll(rememberScrollState())
                .onPreviewKeyEvent { event ->
                    if (event.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
                    val step = when (tvRemoteAction(event.nativeKeyEvent.keyCode)) {
                        TvRemoteAction.Up -> -1
                        TvRemoteAction.Down -> 1
                        else -> return@onPreviewKeyEvent false
                    }
                    // -1 means the ranking has ended in this direction: leave the key alone so focus can reach Close.
                    val target = movedVersionRow(rows.map { it.playable }, active, step)
                    if (target < 0) return@onPreviewKeyEvent false
                    active = target
                    runCatching { requesters.getOrNull(target)?.requestFocus() }
                    true
                },
        ) {
            rows.forEachIndexed { index, version ->
                val selected = version.playable && version.id == choice.selected
                val title = version.label.ifBlank { "Version ${index + 1}" }
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(versionRowHeight(television))
                        // The focused row carries the same ring as every other TV control; a phone has no remote, so
                        // it gets none of the focus bookkeeping.
                        .then(if (television) Modifier.tvFocusVisual(focused = active == index, shape = shape, selected = selected, focusedScale = 1f) else Modifier)
                        .then(if (version.playable) Modifier.focusRequester(requesters[index]) else Modifier)
                        .clickable(
                            enabled = version.playable,
                            onClickLabel = if (version.playable) "Play $title" else null,
                        ) { onPick(version) }
                        .onFocusChanged { if (it.isFocused) active = index }
                        .semantics {
                            contentDescription = buildString {
                                append(title)
                                version.details.forEach { append(", ").append(it) }
                                if (selected) append(", playing")
                                if (!version.playable) append(", not playable")
                            }
                        }
                        .padding(horizontal = 10.dp),
                    contentAlignment = Alignment.CenterStart,
                ) {
                    VersionRow(
                        version = version,
                        title = title,
                        selected = selected,
                        showFile = television && active == index,
                        columns = columns,
                        television = television,
                    )
                }
            }
        }
    }
}

/**
 * The phone's filter and order controls: a picture size (or all), the order, and whether copies that must be fetched
 * first are hidden. Chips scroll sideways so none wraps onto a second line.
 */
@Composable
private fun VersionControls(view: VersionView, hiddenUncached: Int, onView: (VersionView) -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            FilterChip(view.tier == null, { onView(view.copy(tier = null)) }, { Text("All") })
            listOf(VersionTier.Uhd, VersionTier.FullHd, VersionTier.Hd).forEach { tier ->
                FilterChip(view.tier == tier, { onView(view.copy(tier = tier)) }, { Text(tier.label) })
            }
            // How many of each size the "All" list shows; one tap steps to the next of 10, 25, 50, 100.
            if (view.tier == null) {
                val choices = VersionView.PerTierChoices
                val next = choices[(choices.indexOf(view.perTier) + 1) % choices.size]
                FilterChip(false, { onView(view.copy(perTier = next)) }, { Text("${view.perTier} per size") })
            }
        }
        Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            VersionOrder.entries.forEach { order ->
                FilterChip(view.order == order, { onView(view.copy(order = order)) }, { Text(order.label) })
            }
            FilterChip(
                selected = view.cachedOnly,
                onClick = { onView(view.copy(cachedOnly = !view.cachedOnly)) },
                label = { Text(if (view.cachedOnly && hiddenUncached > 0) "Ready only (+$hiddenUncached hidden)" else "Ready only") },
            )
        }
    }
}

/** Quality · Size · Audio · Source, once, above the list. */
@Composable
private fun VersionHeader(columns: VersionColumns) {
    val style = MaterialTheme.typography.labelSmall.copy(fontSize = MochilFontSize.s12, fontWeight = FontWeight.SemiBold)
    val color = MaterialTheme.colorScheme.onSurfaceVariant
    Row(modifier = Modifier.fillMaxWidth().padding(horizontal = 10.dp), verticalAlignment = Alignment.CenterVertically) {
        Spacer(Modifier.width(columns.mark))
        Text("Quality", Modifier.width(columns.quality), style = style, color = color, maxLines = 1)
        Text("Size", Modifier.width(columns.size), style = style, color = color, maxLines = 1)
        Text("Audio", Modifier.width(columns.audio), style = style, color = color, maxLines = 1)
        Text("Source", Modifier.weight(1f), style = style, color = color, maxLines = 1)
    }
}

@Composable
private fun VersionRow(
    version: VideoPlaybackVersion,
    title: String,
    selected: Boolean,
    showFile: Boolean,
    columns: VersionColumns,
    television: Boolean,
) {
    val facts = remember(version) { versionFacts(version) }
    val fact = MaterialTheme.typography.bodySmall.copy(fontSize = MochilFontSize.s13)
    val strong = if (version.playable) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    Column(verticalArrangement = Arrangement.Center) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.width(columns.mark)) {
                if (selected) Icon(Icons.Filled.Check, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(16.dp))
            }
            Row(Modifier.width(columns.quality), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                if (facts.resolution.isNotEmpty()) VersionChip(facts.resolution, strong, fact.copy(fontWeight = FontWeight.SemiBold))
                if (television && facts.picture.isNotEmpty()) {
                    Text(facts.picture, style = fact.copy(fontSize = MochilFontSize.s12), color = muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
            Text(facts.size, Modifier.width(columns.size), style = fact, color = strong, maxLines = 1)
            Row(Modifier.width(columns.audio), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                facts.languages.take(3).forEach { VersionChip(it, strong, fact.copy(fontSize = MochilFontSize.s12)) }
                if (television && facts.sound.isNotEmpty()) {
                    Text(facts.sound, style = fact.copy(fontSize = MochilFontSize.s12), color = muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
            when {
                // A notice row has no facts of its own, only the sentence the server sent, so that is the line.
                !version.playable -> {
                    Text(title, Modifier.weight(1f), style = fact, color = muted, maxLines = 1, overflow = TextOverflow.MiddleEllipsis)
                    Text("Not playable", style = fact.copy(fontSize = MochilFontSize.s12), color = muted, maxLines = 1)
                }
                facts.source.isNotEmpty() -> Text(facts.source, Modifier.weight(1f), style = fact, color = muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                facts.resolution.isEmpty() && facts.size.isEmpty() && facts.languages.isEmpty() ->
                    Text(title, Modifier.weight(1f), style = fact, color = strong, maxLines = 1, overflow = TextOverflow.MiddleEllipsis)
                else -> Spacer(Modifier.weight(1f))
            }
        }
        if (showFile && version.playable) {
            Text(
                text = title,
                modifier = Modifier.padding(start = columns.mark),
                style = fact.copy(fontSize = MochilFontSize.s11),
                color = muted,
                maxLines = 1,
                overflow = TextOverflow.MiddleEllipsis,
            )
        }
    }
}

@Composable
private fun VersionChip(text: String, color: androidx.compose.ui.graphics.Color, style: androidx.compose.ui.text.TextStyle) {
    Text(
        text = text,
        style = style,
        color = color,
        maxLines = 1,
        modifier = Modifier
            .background(MaterialTheme.colorScheme.surfaceVariant, RoundedCornerShape(6.dp))
            .padding(horizontal = 6.dp, vertical = 1.dp),
    )
}
