package net.kdhmedia.mochil.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.jellyfin.JellyfinLibraryRegistry
import net.kdhmedia.mochil.jellyfin.jellyfinConnectionIdOf
import net.kdhmedia.mochil.jellyfin.jellyfinIsConnectionLibrary
import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoSection

/**
 * One registry for the composition: it holds no state, but building it per call is a pointless allocation and a
 * different instance defeats `remember` keys downstream.
 */
@Composable
internal fun rememberJellyfinRegistry(): JellyfinLibraryRegistry {
    val context = LocalContext.current.applicationContext
    return remember(context) { JellyfinLibraryRegistry(context) }
}

/**
 * The rows a Jellyfin connection's screen draws, or none for every other library.
 *
 * Read from the directory rather than the network: a refresh writes the directory, and a server that is off-network
 * keeps the rows it last answered with. Nothing is fetched here, so entering the screen is instant and back from a
 * catalog costs no request.
 */
@Composable
internal fun rememberJellyfinSections(libraryId: String?): List<VideoSection> {
    val registry = rememberJellyfinRegistry()
    return remember(libraryId, registry) {
        if (libraryId == null || !jellyfinIsConnectionLibrary(libraryId)) {
            emptyList()
        } else {
            registry.sections(jellyfinConnectionIdOf(libraryId))
        }
    }
}

/**
 * Above a catalog's grid on a phone: the catalog's name and the way back to its server's rows.
 *
 * The TV surface does not need this — Back already returns to the rows there — but a phone user should not have to
 * discover the system gesture to leave one catalog.
 */
@Composable
internal fun CatalogBackBar(name: String, modifier: Modifier = Modifier, onBack: () -> Unit) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(start = 4.dp, end = 8.dp, top = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        IconButton(onClick = onBack) {
            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back to catalogs")
        }
        Text(
            name,
            style = MaterialTheme.typography.titleMedium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/**
 * A Jellyfin connection as its catalogs: one heading per section the server gave, the catalogs under it in the
 * server's order, and nothing at all for a section with no catalogs.
 */
@Composable
internal fun JellyfinCatalogRows(
    sections: List<VideoSection>,
    onOpen: (VideoCatalog) -> Unit,
    modifier: Modifier = Modifier,
) {
    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp),
    ) {
        sections.forEachIndexed { index, section ->
            // Keyed on the catalog a section starts with, not on its title: a mixed catalog is drawn under its own
            // name and the server may repeat one, so two sections can share a title -- and a repeated lazy-list key
            // throws during composition. Library ids are unique by construction.
            item(key = "section:${section.catalogs.firstOrNull()?.libraryId ?: index}") {
                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Text(
                        section.title,
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(start = 4.dp, bottom = 4.dp),
                    )
                    section.catalogs.forEach { catalog ->
                        CatalogRow(catalog, onOpen)
                    }
                }
            }
        }
    }
}

@Composable
private fun CatalogRow(catalog: VideoCatalog, onOpen: (VideoCatalog) -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable { onOpen(catalog) }
            .padding(horizontal = 4.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(
            catalog.name,
            style = MaterialTheme.typography.bodyLarge,
            modifier = Modifier.weight(1f),
        )
        if (catalog.count > 0) {
            Text(
                catalog.count.toString(),
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Icon(
            Icons.AutoMirrored.Filled.KeyboardArrowRight,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/**
 * The same catalogs on a TV: headings and focusable pills, so the remote can walk them with the D-pad and every pill
 * is already a `Role.Tab` target of a size that survives across the room.
 */
@Composable
internal fun TvJellyfinCatalogRows(
    sections: List<VideoSection>,
    onOpen: (VideoCatalog) -> Unit,
    modifier: Modifier = Modifier,
) {
    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 28.dp, end = 28.dp, top = 12.dp, bottom = 32.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp),
    ) {
        sections.forEachIndexed { index, section ->
            // Same key rule as the phone screen: titles can repeat, catalog ids cannot.
            item(key = "section:${section.catalogs.firstOrNull()?.libraryId ?: index}") {
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text(
                        section.title,
                        style = MaterialTheme.typography.titleLarge,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        section.catalogs.forEach { catalog ->
                            TvPill(label = catalog.name, selected = false, onClick = { onOpen(catalog) })
                        }
                    }
                }
            }
        }
    }
}
