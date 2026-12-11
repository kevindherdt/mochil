package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import net.kdhmedia.mochil.ui.theme.MochilSpace
import net.kdhmedia.mochil.video.BrowseRowSettings
import net.kdhmedia.mochil.video.VideoCatalog

/**
 * The catalogs that only narrow a library (By Year, Language) behind one control instead of a row each. Choosing one
 * hands it back; the route opens the same full grid "See all" does.
 */
@Composable
internal fun FiltersDialog(filters: List<VideoCatalog>, onOpen: (VideoCatalog) -> Unit, onDismiss: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(BROWSE_FILTERS) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(MochilSpace.s4)) {
                filters.forEach { filter -> TextButton(onClick = { onOpen(filter) }, modifier = Modifier.fillMaxWidth()) { Text(filter.name) } }
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text(BROWSE_DONE) } },
    )
}

/**
 * Which rows the page shows and in what order: a checkbox to show or hide, and Up/Down to move.
 *
 * Buttons rather than drag handles because a drag is invisible to TalkBack and to a D-pad, and moving a row one place
 * at a time is the whole of what anyone does here. Every catalog is listed, hidden ones too, so a hidden row can be
 * brought back from the same list.
 */
@Composable
internal fun EditRowsDialog(
    rows: List<VideoCatalog>,
    settings: BrowseRowSettings,
    onToggle: (VideoCatalog) -> Unit,
    onMove: (VideoCatalog, Int) -> Unit,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(BROWSE_EDIT_ROWS) },
        text = {
            LazyColumn {
                itemsIndexed(rows, key = { _, row -> row.libraryId }) { index, row ->
                    val shown = row.libraryId !in settings.hidden
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(checked = shown, onCheckedChange = { onToggle(row) })
                        Text(row.name, Modifier.weight(1f), style = MaterialTheme.typography.bodyLarge, maxLines = 1)
                        TextButton(onClick = { onMove(row, -1) }, enabled = index > 0) { Text(BROWSE_UP) }
                        TextButton(onClick = { onMove(row, 1) }, enabled = index < rows.lastIndex) { Text(BROWSE_DOWN) }
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text(BROWSE_DONE) } },
    )
}

internal const val BROWSE_EDIT_ROWS = "Rows"
internal const val BROWSE_DONE = "Done"
internal const val BROWSE_UP = "Up"
internal const val BROWSE_DOWN = "Down"
