package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import net.kdhmedia.mochil.ui.kit.HeaderIconButton
import net.kdhmedia.mochil.ui.kit.LucideIcons
import net.kdhmedia.mochil.ui.kit.Pill
import net.kdhmedia.mochil.ui.kit.PillItem
import net.kdhmedia.mochil.ui.kit.PillRow
import net.kdhmedia.mochil.ui.theme.MochilSpace
import net.kdhmedia.mochil.video.BrowseEntry
import net.kdhmedia.mochil.video.BrowsePage
import net.kdhmedia.mochil.video.BrowseRowLoad
import net.kdhmedia.mochil.video.BrowseRowSettings
import net.kdhmedia.mochil.video.BrowseSearchState
import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoShow
import net.kdhmedia.mochil.video.browseEntries
import net.kdhmedia.mochil.video.browseRowKey

/** What a poster draws from: how to turn a catalog path into an address, and who may ask for it. */
internal class PosterRowsState(val artwork: (String) -> String, val auth: String?)

/** What a tap on a row does. The page owns none of it: the route decides what opening a title means. */
internal class PosterRowsActions(
    val needRow: (VideoCatalog, Boolean) -> Unit,
    val releaseRow: (VideoCatalog, Boolean) -> Unit,
    val seeAll: (VideoCatalog) -> Unit,
    val openItem: (VideoItem) -> Unit,
    val openShow: (VideoCatalog, VideoShow) -> Unit,
    val playResume: (VideoItem) -> Unit,
)

/** Everything the page above the grids needs, gathered so the composable below stays a description of the page. */
internal class PosterRowsModel(
    val series: Boolean,
    val hasMovies: Boolean,
    val hasSeries: Boolean,
    val page: BrowsePage,
    val resume: List<VideoItem>,
    val loads: Map<String, BrowseRowLoad>,
    val settings: BrowseRowSettings,
    val search: BrowseSearchState,
)

/**
 * The phone's Jellyfin page: a Movies/Series switch, "Continue Playing", then one poster row per catalog.
 *
 * Search, Filters and Edit rows are controls in the toolbar and open over the rows, not part of them, so the page
 * body is posters and headings and nothing else. While a search is typed the rows give way to its results, one group
 * per catalog that had a match.
 */
@Composable
internal fun PosterRowsBrowse(
    model: PosterRowsModel,
    state: PosterRowsState,
    actions: PosterRowsActions,
    onSeries: (Boolean) -> Unit,
    onSearch: (String) -> Unit,
    onToggleRow: (VideoCatalog) -> Unit,
    onMoveRow: (VideoCatalog, Int) -> Unit,
    onOpenFilter: (VideoCatalog) -> Unit,
    modifier: Modifier = Modifier,
) {
    var searching by rememberSaveable { mutableStateOf(false) }
    var filtersOpen by remember { mutableStateOf(false) }
    var editing by remember { mutableStateOf(false) }
    val entries = remember(model.page, model.resume) { browseEntries(model.page, model.resume) }
    val results = model.search

    Column(modifier.fillMaxSize()) {
        Row(
            Modifier.fillMaxWidth().padding(start = MochilSpace.s16, end = MochilSpace.s8),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(MochilSpace.s4),
        ) {
            // Two tabs, and only when the server keeps something under both: a single tab is a dead control.
            if (model.hasMovies && model.hasSeries) {
                PillRow(
                    items = listOf(PillItem(MOVIES_TAB, BROWSE_MOVIES), PillItem(SERIES_TAB, BROWSE_SERIES)),
                    activeId = if (model.series) SERIES_TAB else MOVIES_TAB,
                    onSelect = { onSeries(it == SERIES_TAB) },
                    modifier = Modifier.weight(1f),
                )
            } else {
                Box(Modifier.weight(1f))
            }
            HeaderIconButton(LucideIcons.Search, "Search every catalog", { searching = !searching; if (!searching) onSearch("") }, active = searching)
            HeaderIconButton(LucideIcons.List, "Choose which rows to show", { editing = true })
            if (model.page.filters.isNotEmpty()) {
                Pill(BROWSE_FILTERS, selected = false, onClick = { filtersOpen = true }, role = Role.Button, icon = LucideIcons.Layers)
            }
        }
        if (searching) {
            // A local draft for the same reason as the television field: the collected query lags a keystroke behind.
            var draft by remember { mutableStateOf(results.query) }
            LaunchedEffect(results.query) {
                if (results.query.isBlank() && draft.isNotBlank()) draft = ""
            }
            OutlinedTextField(
                value = draft,
                onValueChange = { value ->
                    val next = value.take(160)
                    draft = next
                    onSearch(next)
                },
                modifier = Modifier.fillMaxWidth().padding(horizontal = MochilSpace.s16),
                singleLine = true,
                placeholder = { Text(BROWSE_SEARCH_HINT) },
            )
        }
        LazyColumn(
            Modifier.fillMaxSize(),
            contentPadding = PaddingValues(top = MochilSpace.s8, bottom = MochilSpace.s24),
        ) {
            when {
                searching && results.query.trim().length >= 2 -> searchBody(results, state, actions)
                entries.isEmpty() && model.page.filters.isEmpty() -> item(key = "empty") { PageNote(BROWSE_EMPTY) }
                entries.isEmpty() -> item(key = "none") { PageNote(BROWSE_NO_ROWS) }
                else -> items(entries, key = { it.key }) { entry ->
                    when (entry) {
                        is BrowseEntry.Continue -> ContinuePlayingRow(entry.items, state, actions)
                        is BrowseEntry.Row -> CatalogPosterRow(
                            entry.catalog, model.series, model.loads[browseRowKey(entry.catalog, model.series)], state, actions,
                        )
                    }
                }
            }
        }
    }
    if (filtersOpen) FiltersDialog(model.page.filters, onOpen = { filtersOpen = false; onOpenFilter(it) }, onDismiss = { filtersOpen = false })
    if (editing) {
        EditRowsDialog(model.page.editable, model.settings, onToggle = onToggleRow, onMove = onMoveRow, onDismiss = { editing = false })
    }
}

private fun LazyListScope.searchBody(results: BrowseSearchState, state: PosterRowsState, actions: PosterRowsActions) {
    when {
        results.groups.isEmpty() && results.searching -> item(key = "searching") { PageNote(BROWSE_SEARCHING) }
        results.groups.isEmpty() -> item(key = "nothing") { PageNote(BROWSE_NO_MATCH) }
        else -> items(results.groups, key = { "found:" + it.catalog.libraryId }) { group -> PosterRow(group, state, actions) }
    }
}

@Composable
private fun PageNote(text: String) {
    Box(Modifier.fillMaxWidth().padding(MochilSpace.s24), contentAlignment = Alignment.Center) {
        Text(text, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

private const val MOVIES_TAB = "movies"
private const val SERIES_TAB = "series"

internal const val BROWSE_MOVIES = "Movies"
internal const val BROWSE_SERIES = "Series"
internal const val BROWSE_FILTERS = "Filters"
internal const val BROWSE_EMPTY = "This server has no libraries"
internal const val BROWSE_NO_ROWS = "Every row is hidden. Use the list button to show some."
internal const val BROWSE_SEARCH_HINT = "Search every catalog"
internal const val BROWSE_SEARCHING = "Searching…"
internal const val BROWSE_NO_MATCH = "No titles match"
