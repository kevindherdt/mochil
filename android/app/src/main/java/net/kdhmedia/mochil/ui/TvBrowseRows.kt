package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.video.BrowseRowLoad
import net.kdhmedia.mochil.video.BrowseRowSettings
import net.kdhmedia.mochil.video.BrowseSearchState
import net.kdhmedia.mochil.video.VideoBrowseShelf
import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.browseRowKey

/**
 * What the television's poster page needs besides the tab's catalogs: where each row is, how to ask for one and let it
 * go, the search, and the person's choice of rows. Bundled with defaults that do nothing so a page that is only being
 * drawn (a test, a preview) says nothing about any of it.
 */
internal class TvBrowseRows(
    val loads: Map<String, BrowseRowLoad> = emptyMap(),
    val onNeed: (VideoCatalog, Boolean) -> Unit = { _, _ -> },
    val onRelease: (VideoCatalog, Boolean) -> Unit = { _, _ -> },
    val search: BrowseSearchState = BrowseSearchState(),
    val onSearch: (String) -> Unit = {},
    val settings: BrowseRowSettings = BrowseRowSettings(),
    val editable: List<VideoCatalog> = emptyList(),
    val onToggle: (VideoCatalog) -> Unit = {},
    val onMove: (VideoCatalog, Int) -> Unit = { _, _ -> },
)

/**
 * One catalog's row, asked for only while it is composed: the page's LazyColumn composes the rows near the viewport and
 * no others, so this is what keeps a server with thirty catalogs to a handful of requests. A row that has landed is
 * drawn by [shelf]; one that is out draws its heading over grey posters; one with nothing in it draws nothing.
 */
@Composable
internal fun TvLazyShelf(catalog: VideoCatalog, series: Boolean, rows: TvBrowseRows, shelf: @Composable (VideoBrowseShelf) -> Unit) {
    DisposableEffect(browseRowKey(catalog, series)) {
        rows.onNeed(catalog, series)
        onDispose { rows.onRelease(catalog, series) }
    }
    when (val load = rows.loads[browseRowKey(catalog, series)]) {
        is BrowseRowLoad.Ready -> shelf(load.shelf)
        BrowseRowLoad.Empty -> Unit
        else -> Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(
                catalog.name,
                modifier = Modifier.padding(start = 8.dp),
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
            )
            Row(Modifier.padding(start = 8.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                repeat(6) { Box(Modifier.width(TV_BROWSE_POSTER_WIDTH).aspectRatio(2f / 3f).clip(RoundedCornerShape(8.dp)).shimmer()) }
            }
        }
    }
}

@Composable
internal fun TvBrowseSearchField(query: String, onQuery: (String) -> Unit) {
    // Hold the typed draft locally: the collected query arrives a frame or more late, and drawing it directly made a
    // fast typist's next keystroke replace the previous one before it reached the state.
    var draft by remember { mutableStateOf(query) }
    LaunchedEffect(query) {
        if (query.isBlank() && draft.isNotBlank()) draft = ""
    }
    OutlinedTextField(
        value = draft,
        onValueChange = { value ->
            val next = value.take(160)
            draft = next
            onQuery(next)
        },
        modifier = Modifier.fillMaxWidth().padding(start = 8.dp, end = 8.dp),
        singleLine = true,
        placeholder = { Text(BROWSE_SEARCH_HINT) },
    )
}

/** Search results as shelves, one per catalog that had a match; [shelf] draws each the way the page draws a row. */
internal fun LazyListScope.tvBrowseSearchItems(search: BrowseSearchState, shelf: @Composable (VideoBrowseShelf) -> Unit) {
    when {
        search.groups.isEmpty() -> item(key = "search-note") {
            Text(
                if (search.searching) BROWSE_SEARCHING else BROWSE_NO_MATCH,
                modifier = Modifier.padding(start = 8.dp, top = 12.dp),
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        else -> items(search.groups, key = { "found:" + it.catalog.libraryId }) { group -> shelf(group) }
    }
}
