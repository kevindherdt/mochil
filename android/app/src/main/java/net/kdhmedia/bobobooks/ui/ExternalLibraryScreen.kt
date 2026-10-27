package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import coil3.compose.AsyncImage
import net.kdhmedia.bobobooks.external.ExternalLibraryTitle
import net.kdhmedia.bobobooks.external.ExternalLibraryViewModel
import net.kdhmedia.bobobooks.opds.OpdsViewModel

/** Saved publications from user-configured OPDS catalogues. */
@Composable
fun ExternalLibraryScreen(
    onBack: () -> Unit,
    external: ExternalLibraryViewModel = viewModel(),
    opds: OpdsViewModel = viewModel(),
) {
    val state by external.state.collectAsStateWithLifecycle()
    val opdsState by opds.state.collectAsStateWithLifecycle()
    val titles = state.items.filter { it.providerId == "opds" }
    var pendingRemoval by rememberSaveable { mutableStateOf<String?>(null) }
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) { external.refresh() }

    Column(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth().padding(8.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back") }
            Column(Modifier.weight(1f)) {
                Text("Saved library", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.SemiBold)
                Text("Publications saved from your OPDS catalogues", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        (state.message ?: opdsState.message)?.let {
            Text(it, Modifier.padding(horizontal = 20.dp, vertical = 6.dp).semantics { liveRegion = LiveRegionMode.Polite }, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
        }
        LazyColumn(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            if (state.loading && titles.isEmpty()) item {
                Row(Modifier.fillParentMaxWidth().padding(32.dp), horizontalArrangement = Arrangement.Center) { CircularProgressIndicator() }
            }
            if (!state.loading && titles.isEmpty()) item {
                Column(Modifier.fillParentMaxSize().padding(32.dp), verticalArrangement = Arrangement.Center, horizontalAlignment = Alignment.CenterHorizontally) {
                    Text("Your saved library is empty", style = MaterialTheme.typography.titleLarge)
                    Text("Open an OPDS catalogue and use its bookmark action to save a publication.", Modifier.padding(top = 8.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            items(titles, key = ExternalLibraryTitle::id) { title ->
                val canOpen = !title.localAcquisitionUrl.isNullOrBlank()
                Row(
                    Modifier.fillMaxWidth().then(if (canOpen) Modifier.clickable(role = Role.Button, onClickLabel = "Open ${title.name}") { opds.openSaved(title) } else Modifier).padding(horizontal = 20.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    title.artworkUrl?.let { artwork ->
                        AsyncImage(artwork, "Cover of ${title.name}", Modifier.size(48.dp, 68.dp).clip(RoundedCornerShape(7.dp)), contentScale = ContentScale.Crop)
                    }
                    Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text(title.name, style = MaterialTheme.typography.titleMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                        if (title.authors.isNotEmpty()) Text(title.authors.joinToString(), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Text(if (title.pendingSync) "Waiting to sync" else "Saved from OPDS", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    if (title.id in state.removingIds) CircularProgressIndicator(Modifier.padding(12.dp), strokeWidth = 2.dp)
                    else IconButton(onClick = { pendingRemoval = title.id }) { Icon(Icons.Outlined.Delete, "Remove ${title.name} from saved library") }
                }
            }
        }
    }

    pendingRemoval?.let { id -> titles.firstOrNull { it.id == id }?.let { title ->
        AlertDialog(
            onDismissRequest = { pendingRemoval = null },
            title = { Text("Remove ${title.name}?") },
            text = { Text("This removes the saved entry. Any downloaded file is kept.") },
            confirmButton = { TextButton(onClick = { external.remove(title); pendingRemoval = null }) { Text("Remove") } },
            dismissButton = { TextButton(onClick = { pendingRemoval = null }) { Text("Cancel") } },
        )
    } }
}
