package net.kdhmedia.bobobooks.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.runtime.Composable
import net.kdhmedia.bobobooks.catalogue.BookSummary
import net.kdhmedia.bobobooks.catalogue.LibraryState
import net.kdhmedia.bobobooks.catalogue.PublicationCollection
import net.kdhmedia.bobobooks.catalogue.PublicationLayout
import net.kdhmedia.bobobooks.catalogue.currentLayout

@Composable
internal fun PublicationCollections(
    state: LibraryState,
    coverUrl: (BookSummary) -> String?,
    header: String?,
    onOpen: (PublicationCollection) -> Unit,
    onClose: () -> Unit,
    onRead: (BookSummary) -> Unit,
    onCollect: (BookSummary) -> Unit,
) {
    val selected = state.selectedCollection
    if (selected == null) {
        if (state.collections.isEmpty()) return PublicationEmpty("No collections yet. Long-press a book or series to create one.")
        LazyColumn(Modifier.fillMaxSize(), contentPadding = androidx.compose.foundation.layout.PaddingValues(vertical = 8.dp)) {
            items(state.collections, key = PublicationCollection::id) { collection ->
                Row(
                    Modifier.fillMaxWidth().clickable(role = Role.Button, onClickLabel = "Open ${collection.name}") { onOpen(collection) }
                        .padding(horizontal = 20.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                        Text(collection.name, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Text("${collection.count} ${if (collection.count == 1) "item" else "items"}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        }
        return
    }
    BackHandler(onBack = onClose)
    Column(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onClose) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back to collections") }
            Text(selected.name, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        when {
            state.groupLoading -> AccessibleLoadingIndicator("Loading collection", Modifier.fillMaxSize())
            state.groupError != null -> PublicationEmpty(state.groupError)
            state.seriesBooks.isEmpty() -> PublicationEmpty("This collection is empty.")
            state.currentLayout() == PublicationLayout.Covers -> BookGrid(state.seriesBooks, coverUrl, header, null, onRead, onCollect, {}, {})
            else -> BookList(state.seriesBooks, coverUrl, header, null, onRead, onCollect, {}, {})
        }
    }
}
