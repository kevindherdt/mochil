package net.kdhmedia.mochil.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.LocalMinimumInteractiveComponentSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.catalogue.BookStatusFilter
import net.kdhmedia.mochil.catalogue.LibrarySummary
import net.kdhmedia.mochil.ui.kit.ChipRow
import net.kdhmedia.mochil.ui.kit.LucideIcons
import net.kdhmedia.mochil.ui.kit.PillItem
import net.kdhmedia.mochil.ui.theme.MochilChrome
import net.kdhmedia.mochil.ui.theme.MochilRadius
import net.kdhmedia.mochil.ui.theme.MochilSpace

/** The reading-status chips: which one is chosen and what a tap does. Present only where the view has a list to filter. */
internal data class StatusChips(val active: BookStatusFilter, val counts: Map<BookStatusFilter, Int> = emptyMap(), val onSelect: (BookStatusFilter) -> Unit)

/**
 * The Library header on the phone (web/src/features/library/screens/LibraryScreen.tsx, ScreenHeader; design of record
 * docs/ui-shelf-navigation.md §3): the open shelf's name, and beside it one control that changes shelf. Under them the status
 * chips at the left and the screen's own tools (search, view) at the right.
 *
 * The shelf row used to be a pill per library. A shelf is a place, not a filter, so eleven of them on one row read as filters
 * and the twelfth was off-screen: the row is now a heading — which is also what tells you where you are once the pills are
 * gone — plus a "Shelf" menu that lists every shelf with the open one ticked. It costs one tap to change shelf, and the heading
 * and the control share a fixed geometry so the control does not wander as the name's length changes.
 *
 * The row of tools is kept for every library whose screen puts tools there, empty or not: the screen below hands its tools up a frame
 * after it first draws, and a row that appeared then would push the covers down under the reader's thumb.
 * Both rows are 44dp targets, so the band is 88dp where the web's is 80.
 */
@Composable
internal fun LibraryHeader(
    libraries: List<LibrarySummary>,
    selected: LibrarySummary?,
    onSelect: (LibrarySummary) -> Unit,
    statusChips: StatusChips?,
    actions: List<HeaderAction>?,
    offlineMessage: String?,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
    switcher: Boolean = true,
    /**
     * False for a shelf whose screen keeps its own controls (music), so the band is not a blank row above them. The row is still
     * drawn when there are chips to put in it: a shelf's status is the header's to show whether or not the screen brings tools.
     */
    toolsRow: Boolean = true,
) {
    Column(modifier.fillMaxWidth()) {
        if (selected != null && !isVault(selected)) {
            val shelves = remember(libraries) { libraries.filterNot(::isVault) }
            CompositionLocalProvider(LocalMinimumInteractiveComponentSize provides MochilChrome.touchMin) {
                Row(
                    Modifier.fillMaxWidth().height(MochilChrome.touchMin),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(MochilSpace.s12),
                ) {
                    Text(
                        selected.name,
                        Modifier.weight(1f),
                        style = MaterialTheme.typography.titleLarge,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (switcher && shelves.size > 1) ShelfMenu(shelves, selected, onSelect)
                }
            }
            if (toolsRow || statusChips != null) Row(Modifier.fillMaxWidth().heightIn(min = MochilChrome.touchMin), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.weight(1f)) { if (statusChips != null) StatusChipRow(statusChips) }
                actions?.let { HeaderActionButtons(it) }
            }
        }
        if (offlineMessage != null) Row(verticalAlignment = Alignment.CenterVertically) {
            Text(offlineMessage, Modifier.weight(1f), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
            TextButton(onClick = onRetry) { Text("Retry") }
        }
    }
}

/**
 * One control that changes shelf: the open shelf's glyph, the word "Shelf" and a chevron, opening a menu that lists every shelf.
 *
 * The label names the dimension rather than the value — the heading beside it already says which shelf is open, and "Books ⌄"
 * next to a title reading "Books" was the duplicate this change exists to remove. The menu flips away from the window edge on its
 * own and ticks the open shelf, so the row that is chosen is visible without reading the heading again.
 */
@Composable
private fun ShelfMenu(shelves: List<LibrarySummary>, selected: LibrarySummary, onSelect: (LibrarySummary) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box {
        TextButton(
            onClick = { open = true },
            modifier = Modifier.semantics { contentDescription = "Switch shelf" },
            shape = RoundedCornerShape(MochilRadius.pill),
            contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = MochilSpace.s12),
            colors = androidx.compose.material3.ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.onSurface),
        ) {
            Icon(libraryGlyph(selected.kind, selected.id), contentDescription = null, modifier = Modifier.size(MochilChrome.iconSmall))
            Text("Shelf", Modifier.padding(start = MochilSpace.s4), style = MaterialTheme.typography.labelLarge)
            Icon(
                LucideIcons.ChevronRight,
                contentDescription = null,
                modifier = Modifier.padding(start = MochilSpace.s4).size(MochilChrome.iconSmall).rotate(90f),
            )
        }
        DropdownMenu(expanded = open, onDismissRequest = { open = false }, modifier = Modifier.widthIn(min = 200.dp)) {
            Text(
                "Shelves",
                Modifier.padding(start = MochilSpace.s16, top = MochilSpace.s8, bottom = MochilSpace.s4),
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            shelves.forEach { shelf ->
                val current = shelf.id == selected.id
                DropdownMenuItem(
                    text = {
                        Text(
                            shelf.name,
                            style = MaterialTheme.typography.bodyMedium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    },
                    leadingIcon = { Icon(libraryGlyph(shelf.kind, shelf.id), contentDescription = null, modifier = Modifier.size(MochilChrome.iconSmall)) },
                    trailingIcon = if (current) {
                        { Icon(Icons.Filled.Check, contentDescription = "Open", modifier = Modifier.size(MochilChrome.iconSmall)) }
                    } else null,
                    modifier = if (current) Modifier.background(MaterialTheme.colorScheme.surfaceVariant) else Modifier,
                    onClick = { open = false; if (!current) onSelect(shelf) },
                )
            }
        }
    }
}

/** The chips on their own, for the wide layout, which has no shelf row. */
@Composable
internal fun StatusChipRow(chips: StatusChips, modifier: Modifier = Modifier) {
    val items = BookStatusFilter.entries.map { PillItem(it.name, it.label, count = chips.counts[it]) }
    ChipRow(items, chips.active.name, { id -> chips.onSelect(BookStatusFilter.valueOf(id)) }, modifier)
}
