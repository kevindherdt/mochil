package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.DeleteOutline
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import net.kdhmedia.bobobooks.catalogue.DownloadedPublication
import net.kdhmedia.bobobooks.catalogue.DownloadsState
import net.kdhmedia.bobobooks.catalogue.catalogueItemIdentityKey

@Composable
fun DownloadsScreen(
    state: DownloadsState,
    onRefresh: () -> Unit,
    onOpen: (DownloadedPublication) -> Unit,
    onRemove: (DownloadedPublication) -> Unit,
) {
    var pendingRemoval by remember { mutableStateOf<DownloadedPublication?>(null) }
    LaunchedEffect(Unit) { onRefresh() }
    Column(Modifier.fillMaxSize()) {
        Text("Downloads", modifier = Modifier.padding(horizontal = 20.dp, vertical = 16.dp), style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.SemiBold)
        if (state.error != null) Text(state.error, modifier = Modifier.padding(horizontal = 20.dp), color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
        if (state.items.isEmpty()) {
            Box(Modifier.fillMaxSize().padding(32.dp), contentAlignment = Alignment.Center) {
                Text("Books you open are kept here for offline reading.", color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        } else {
            LazyColumn(Modifier.fillMaxSize()) {
                items(state.items, key = { catalogueItemIdentityKey(it.libraryId, it.bookId) }) { item ->
                    Row(
                        Modifier.fillMaxWidth().clickable(onClickLabel = "Open ${item.title}", role = Role.Button) { onOpen(item) }.padding(start = 20.dp, end = 8.dp, top = 12.dp, bottom = 12.dp),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(Modifier.weight(1f)) {
                            Text(item.title, style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
                            Text(
                                listOf(item.authors.takeIf(String::isNotBlank), item.format.uppercase(), formatDownloadSize(item.size)).filterNotNull().joinToString(" · "),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        IconButton(onClick = { pendingRemoval = item }) {
                            Icon(Icons.Default.DeleteOutline, contentDescription = "Remove ${item.title} from this device")
                        }
                    }
                }
            }
        }
    }
    pendingRemoval?.let { item ->
        AlertDialog(
            onDismissRequest = { pendingRemoval = null },
            title = { Text("Remove download?") },
            text = { Text("${item.title} will be removed from this device. The server copy is not changed.") },
            confirmButton = { TextButton(onClick = { pendingRemoval = null; onRemove(item) }) { Text("Remove") } },
            dismissButton = { TextButton(onClick = { pendingRemoval = null }) { Text("Cancel") } },
        )
    }
}

private fun formatDownloadSize(bytes: Long): String {
    val mib = bytes / (1024.0 * 1024.0)
    return if (mib >= 1024) "%.1f GB".format(mib / 1024.0) else "%.1f MB".format(mib)
}
