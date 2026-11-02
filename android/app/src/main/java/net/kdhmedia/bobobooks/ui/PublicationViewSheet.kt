package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ViewList
import androidx.compose.material.icons.filled.GridView
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import net.kdhmedia.bobobooks.catalogue.LibraryState
import net.kdhmedia.bobobooks.catalogue.PublicationGrouping
import net.kdhmedia.bobobooks.catalogue.PublicationLayout
import net.kdhmedia.bobobooks.catalogue.currentLayout

/** What a book library can show. "All books" is the one with a sort, so its sort row only appears once it is chosen. */
internal val publicationShowChoices = listOf(PublicationGrouping.Series, PublicationGrouping.Authors, PublicationGrouping.Books, PublicationGrouping.Collections, PublicationGrouping.Continue)
internal val publicationSortChoices = listOf("" to "Title", "author" to "Author", "series" to "Series", "recent" to "Recently added")

internal fun publicationShowLabel(grouping: PublicationGrouping) = when (grouping) {
    PublicationGrouping.Continue -> "In progress"
    PublicationGrouping.Books, PublicationGrouping.Recent -> "All books"
    PublicationGrouping.Series -> "Series"
    PublicationGrouping.Authors -> "Authors"
    PublicationGrouping.Collections -> "Collections"
}

/** Recently added is the same list as All books ordered by date, so both count as "All books" being on. */
internal fun publicationShowSelected(current: PublicationGrouping, choice: PublicationGrouping) =
    current == choice || (choice == PublicationGrouping.Books && current == PublicationGrouping.Recent)

/**
 * One small sheet for how a library looks: what to show, how to order the books when it is all books, and covers or list.
 * Every choice is a chip, so the current state reads at a glance; the sheet closes after a choice, except picking All books, which
 * leaves the sort row in view.
 */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
internal fun PublicationViewSheet(
    state: LibraryState,
    onGrouping: (PublicationGrouping) -> Unit,
    onSort: (String) -> Unit,
    onLayout: (PublicationLayout) -> Unit,
    onClose: () -> Unit,
) {
    val covers = state.currentLayout() == PublicationLayout.Covers
    val allBooks = state.grouping == PublicationGrouping.Books || state.grouping == PublicationGrouping.Recent
    ModalBottomSheet(onDismissRequest = onClose) {
        Column(Modifier.fillMaxWidth().navigationBarsPadding().padding(horizontal = 20.dp, vertical = 4.dp).padding(bottom = 16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            SheetLabel("Show")
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                publicationShowChoices.forEach { choice ->
                    FilterChip(
                        selected = publicationShowSelected(state.grouping, choice),
                        onClick = { onGrouping(choice); if (choice != PublicationGrouping.Books) onClose() },
                        label = { Text(publicationShowLabel(choice)) },
                    )
                }
            }
            if (allBooks) {
                SheetLabel("Order by")
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    publicationSortChoices.forEach { (key, label) ->
                        FilterChip(
                            selected = (state.grouping == PublicationGrouping.Books && state.sort == key) || (state.grouping == PublicationGrouping.Recent && key == "recent"),
                            onClick = { onSort(key); onClose() },
                            label = { Text(label) },
                        )
                    }
                }
            }
            SheetLabel("Layout")
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                FilterChip(selected = covers, onClick = { onLayout(PublicationLayout.Covers); onClose() }, label = { Text("Covers") }, leadingIcon = { Icon(Icons.Default.GridView, null, Modifier.size(18.dp)) })
                FilterChip(selected = !covers, onClick = { onLayout(PublicationLayout.List); onClose() }, label = { Text("List") }, leadingIcon = { Icon(Icons.AutoMirrored.Filled.ViewList, null, Modifier.size(18.dp)) })
            }
        }
    }
}

@Composable
private fun SheetLabel(text: String) {
    Text(text, Modifier.padding(top = 6.dp), style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
}
