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
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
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
internal fun CatalogBackBar(
    name: String,
    details: String? = null,
    backLabel: String = "Back to catalogs",
    modifier: Modifier = Modifier,
    onBack: () -> Unit,
) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(start = 4.dp, end = 8.dp, top = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        IconButton(onClick = onBack) {
            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = backLabel)
        }
        Column(Modifier.weight(1f)) {
            Text(
                name,
                style = MaterialTheme.typography.titleMedium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            // Where this catalog came from, when it is a collection opened from one: the collection's own name alone
            // would leave the viewer on a page that looks like a library with no way to tell which library it is.
            if (details != null) {
                Text(
                    details,
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

/** One drawable catalog row: stable key, label and item count. */
internal data class CatalogRowModel(val key: String, val name: String, val count: Int)

/** One section of rows with a muted heading. */
internal data class CatalogRowSectionModel(val key: String, val title: String, val rows: List<CatalogRowModel>)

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
    val rows = remember(sections) {
        sections.mapIndexed { index, section ->
            CatalogRowSectionModel(
                // Keyed on the catalog a section starts with, not on its title: a mixed catalog is drawn under its own
                // name and the server may repeat one, so two sections can share a title -- and a repeated lazy-list key
                // throws during composition. Library ids are unique by construction.
                key = section.catalogs.firstOrNull()?.libraryId ?: "index:$index",
                title = section.title,
                rows = section.catalogs.map { CatalogRowModel(it.libraryId, it.name, it.count) },
            )
        }
    }
    val byKey = remember(sections) { sections.flatMap { section -> section.catalogs }.associateBy { it.libraryId } }
    CatalogRowSections(rows, onOpen = { key -> byKey[key]?.let(onOpen) }, modifier = modifier)
}

/**
 * The shared sectioned catalog list used by a Jellyfin connection's device-direct screen and a connected
 * connection's hub: muted section headings above full-width clickable rows (name, count, chevron), one focus
 * target per row so remote/D-pad navigation reads like the rest of the TV library screens.
 *
 * When [focusOnOpen] is set (the TV hub), the first row takes focus on entry and [initialFocusKey] — the row the
 * viewer was on before opening a catalog — takes it back on return instead of leaving the ring nowhere.
 */
@Composable
internal fun CatalogRowSections(
    sections: List<CatalogRowSectionModel>,
    onOpen: (String) -> Unit,
    modifier: Modifier = Modifier,
    title: String? = null,
    initialFocusKey: String? = null,
    focusOnOpen: Boolean = false,
    onRowFocused: (String) -> Unit = {},
) {
    val listState = rememberLazyListState()
    val allRows = remember(sections) { sections.flatMap { it.rows } }
    val focusTarget = remember(sections, initialFocusKey) {
        initialFocusKey?.takeIf { key -> allRows.any { it.key == key } } ?: allRows.firstOrNull()?.key
    }
    val focusRequester = remember { FocusRequester() }
    LaunchedEffect(sections, focusOnOpen, title) {
        if (!focusOnOpen) return@LaunchedEffect
        val target = focusTarget ?: return@LaunchedEffect
        val sectionIndex = sections.indexOfFirst { section -> section.rows.any { it.key == target } }
        if (sectionIndex >= 0) {
            runCatching { listState.scrollToItem(sectionIndex + if (title != null) 1 else 0) }
            focusRequester.requestFocusSoon(frames = 30)
        }
    }
    LazyColumn(
        state = listState,
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp),
    ) {
        if (title != null) {
            item(key = "title") {
                Text(
                    title,
                    style = MaterialTheme.typography.headlineSmall,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.padding(start = 4.dp, top = 4.dp, bottom = 4.dp),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        sections.forEach { section ->
            item(key = "section:${section.key}") {
                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Text(
                        section.title,
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(start = 4.dp, bottom = 4.dp),
                    )
                    section.rows.forEach { row ->
                        CatalogRowItem(
                            row = row,
                            onOpen = onOpen,
                            focusRequester = focusRequester.takeIf { row.key == focusTarget },
                            onFocused = { onRowFocused(row.key) },
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun CatalogRowItem(
    row: CatalogRowModel,
    onOpen: (String) -> Unit,
    focusRequester: FocusRequester?,
    onFocused: () -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .then(if (focusRequester != null) Modifier.focusRequester(focusRequester) else Modifier)
            .onFocusChanged { if (it.isFocused) onFocused() }
            .clickable {
                onFocused()
                onOpen(row.key)
            }
            .padding(horizontal = 4.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(
            row.name,
            style = MaterialTheme.typography.bodyLarge,
            modifier = Modifier.weight(1f),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (row.count > 0) {
            Text(
                row.count.toString(),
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
