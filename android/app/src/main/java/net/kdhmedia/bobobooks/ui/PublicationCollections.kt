package net.kdhmedia.bobobooks.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Surface
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.outlined.FolderOpen
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.grid.items as gridItems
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
    collectionCoverUrl: (PublicationCollection) -> String?,
    header: String?,
    onOpen: (PublicationCollection) -> Unit,
    onClose: () -> Unit,
    onRead: (BookSummary) -> Unit,
    onCollect: (BookSummary) -> Unit,
) {
    val selected = state.selectedCollection
    if (selected == null) {
        if (state.collections.isEmpty()) return PublicationEmpty("No collections yet. Long-press a book or series to create one.")
        // Covers: two tiles to a row; List: flat rows. The same switch the books use.
        if (state.currentLayout() == PublicationLayout.Covers) androidx.compose.foundation.lazy.grid.LazyVerticalGrid(
            columns = androidx.compose.foundation.lazy.grid.GridCells.Fixed(2), contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            gridItems(state.collections, key = { it.id }) { collection ->
                val cover = collectionCoverUrl(collection)
                Column(
                    Modifier.gridCard().clickable(role = Role.Button, onClickLabel = "Open ${collection.name}") { onOpen(collection) }.padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    // The first cover in front and, for several books, a stack behind it: the same tile the series use.
                    Box(Modifier.fillMaxWidth().aspectRatio(0.75f), contentAlignment = Alignment.Center) {
                        Box(Modifier.fillMaxWidth(if (collection.count > 1) .88f else 1f)) {
                            if (cover == null) Box(Modifier.fillMaxWidth().aspectRatio(0.75f).clip(RoundedCornerShape(12.dp)).background(MaterialTheme.colorScheme.surfaceVariant), contentAlignment = Alignment.Center) {
                                Icon(Icons.Outlined.FolderOpen, null, Modifier.size(40.dp), tint = MaterialTheme.colorScheme.primary)
                            } else {
                                if (collection.count > 1) SeriesStack(cover, header, collection.name, Modifier.fillMaxWidth().aspectRatio(0.75f))
                                PublicationArtwork(cover, header, "Cover of ${collection.name}", Modifier.fillMaxWidth().aspectRatio(0.75f))
                            }
                            Surface(Modifier.align(Alignment.BottomEnd).padding(8.dp), shape = RoundedCornerShape(8.dp), color = MaterialTheme.colorScheme.surface, contentColor = MaterialTheme.colorScheme.onSurface) {
                                Text("${collection.count}", Modifier.padding(horizontal = 7.dp, vertical = 4.dp), style = MaterialTheme.typography.labelSmall)
                            }
                        }
                    }
                    Text(collection.name, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Medium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Text("${collection.count} ${if (collection.count == 1) "book" else "books"}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        } else LazyColumn(Modifier.fillMaxSize()) {
            items(state.collections, key = PublicationCollection::id) { collection ->
                Column {
                    Row(Modifier.fillMaxWidth().clickable(role = Role.Button, onClickLabel = "Open ${collection.name}") { onOpen(collection) }.padding(horizontal = 16.dp, vertical = 14.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                        val cover = collectionCoverUrl(collection)
                        if (cover == null) Icon(Icons.Outlined.FolderOpen, null, Modifier.size(width = 46.dp, height = 46.dp), tint = MaterialTheme.colorScheme.primary)
                        else PublicationArtwork(cover, header, "Cover of ${collection.name}", Modifier.size(width = 46.dp, height = 69.dp).clip(RoundedCornerShape(6.dp)))
                        Column(Modifier.weight(1f)) {
                            Text(collection.name, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            Text("${collection.count} ${if (collection.count == 1) "item" else "items"}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                    androidx.compose.material3.HorizontalDivider(Modifier.padding(start = 76.dp), color = MaterialTheme.colorScheme.outline.copy(alpha = .14f))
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
