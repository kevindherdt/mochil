package net.kdhmedia.mochil.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import net.kdhmedia.mochil.catalogue.ConnectionHubSection
import net.kdhmedia.mochil.catalogue.LibrarySummary

/**
 * The connected Jellyfin connection hub (phone and TV), drawn with the same section headings and focusable
 * catalog rows as the device-direct connection screen: Favorites, Movies, Shows and Files come in from
 * [net.kdhmedia.mochil.catalogue.connectionHubSections] already ordered and with empty sections omitted.
 */
@Composable
internal fun ConnectedConnectionHub(
    sections: List<ConnectionHubSection>,
    onOpen: (LibrarySummary) -> Unit,
    modifier: Modifier = Modifier,
    title: String? = null,
    initialFocusKey: String? = null,
    focusOnOpen: Boolean = false,
    onRowFocused: (String) -> Unit = {},
) {
    val rows = remember(sections) {
        sections.map { section ->
            CatalogRowSectionModel(
                key = section.id,
                title = section.title,
                rows = section.libraries.map { CatalogRowModel(it.id, it.name, it.count) },
            )
        }
    }
    val byId = remember(sections) { sections.flatMap { it.libraries }.associateBy { it.id } }
    CatalogRowSections(
        rows,
        onOpen = { id -> byId[id]?.let(onOpen) },
        modifier = modifier,
        title = title,
        initialFocusKey = initialFocusKey,
        focusOnOpen = focusOnOpen,
        onRowFocused = onRowFocused,
    )
}
