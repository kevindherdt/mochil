package net.kdhmedia.bobobooks.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.FolderOpen
import androidx.compose.material.icons.outlined.GridView
import androidx.compose.material.icons.outlined.Layers
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.automirrored.filled.ViewList
import androidx.compose.material.icons.filled.GridView
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.VerticalDivider
import androidx.compose.material3.FilterChip
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.draw.clip
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.border
import androidx.compose.foundation.background
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.unit.dp
import net.kdhmedia.bobobooks.catalogue.BookSummary
import net.kdhmedia.bobobooks.catalogue.AuthorSummary
import net.kdhmedia.bobobooks.catalogue.LibraryState
import net.kdhmedia.bobobooks.catalogue.PublicationGrouping
import net.kdhmedia.bobobooks.catalogue.PublicationLayout
import net.kdhmedia.bobobooks.catalogue.SeriesSummary
import net.kdhmedia.bobobooks.catalogue.currentLayout
import net.kdhmedia.bobobooks.catalogue.isGrouped

@Composable
fun PublicationScreen(
    state: LibraryState,
    coverUrl: (BookSummary) -> String?,
    seriesCoverUrl: (SeriesSummary) -> String?,
    authorCoverUrl: (AuthorSummary) -> String?,
    authorizationHeader: String?,
    onGrouping: (PublicationGrouping) -> Unit,
    onLayout: (PublicationLayout) -> Unit,
    onOpenSeries: (SeriesSummary) -> Unit,
    onCloseSeries: () -> Unit,
    onOpenAuthor: (AuthorSummary) -> Unit,
    onCloseAuthor: () -> Unit,
    onOpenCollection: (net.kdhmedia.bobobooks.catalogue.PublicationCollection) -> Unit,
    onCloseCollection: () -> Unit,
    onRetrySeries: () -> Unit,
    onReadBook: (BookSummary) -> Unit,
    onCloseBook: () -> Unit,
    onSearch: (String) -> Unit,
    onBucket: (String) -> Unit,
    onDownloadedOnly: (Boolean) -> Unit,
    collectionActions: PublicationCollectionActions,
    onLoadMore: () -> Unit,
    onRetry: () -> Unit,
) {
    var searchExpanded by remember { mutableStateOf(false) }
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val twoPane = usesPublicationTwoPane(maxWidth.value.toInt(), state.selectedBook != null || state.selectedSeries != null || state.selectedAuthor != null)
        if (twoPane) {
            BackHandler(onBack = if (state.selectedBook != null) onCloseBook else if (state.selectedAuthor != null) onCloseAuthor else onCloseSeries)
            Row(Modifier.fillMaxSize()) {
                Box(Modifier.weight(.43f)) {
                    PublicationBrowse(state, coverUrl, seriesCoverUrl, authorCoverUrl, authorizationHeader, onGrouping, onLayout, searchExpanded, { searchExpanded = !searchExpanded }, onOpenSeries, onOpenAuthor, onOpenCollection, onCloseCollection, onRetrySeries, onReadBook, onSearch, onBucket, onDownloadedOnly, collectionActions, onLoadMore, onRetry)
                }
                VerticalDivider()
                Box(Modifier.weight(.57f)) {
                    state.selectedBook?.let { BookDetail(it, coverUrl(it), authorizationHeader, onCloseBook) }
                        ?: state.selectedSeries?.let { SeriesDetail(it, state, coverUrl, authorizationHeader, onCloseSeries, onRetrySeries, onLoadMore, onReadBook, collectionActions) }
                        ?: state.selectedAuthor?.let { AuthorDetail(it, state, coverUrl, authorizationHeader, onCloseAuthor, onRetrySeries, onLoadMore, onReadBook, collectionActions) }
                }
            }
        } else if (state.selectedBook != null) {
            BackHandler(onBack = onCloseBook)
            BookDetail(requireNotNull(state.selectedBook), coverUrl(requireNotNull(state.selectedBook)), authorizationHeader, onCloseBook)
        } else if (state.selectedSeries != null) {
            BackHandler(onBack = onCloseSeries)
            SeriesDetail(requireNotNull(state.selectedSeries), state, coverUrl, authorizationHeader, onCloseSeries, onRetrySeries, onLoadMore, onReadBook, collectionActions)
        } else if (state.selectedAuthor != null) {
            BackHandler(onBack = onCloseAuthor)
            AuthorDetail(requireNotNull(state.selectedAuthor), state, coverUrl, authorizationHeader, onCloseAuthor, onRetrySeries, onLoadMore, onReadBook, collectionActions)
        } else {
            PublicationBrowse(state, coverUrl, seriesCoverUrl, authorCoverUrl, authorizationHeader, onGrouping, onLayout, searchExpanded, { searchExpanded = !searchExpanded }, onOpenSeries, onOpenAuthor, onOpenCollection, onCloseCollection, onRetrySeries, onReadBook, onSearch, onBucket, onDownloadedOnly, collectionActions, onLoadMore, onRetry)
        }
    }
}

@Composable
private fun PublicationBrowse(
    state: LibraryState,
    coverUrl: (BookSummary) -> String?,
    seriesCoverUrl: (SeriesSummary) -> String?,
    authorCoverUrl: (AuthorSummary) -> String?,
    authorizationHeader: String?,
    onGrouping: (PublicationGrouping) -> Unit,
    onLayout: (PublicationLayout) -> Unit,
    searchExpanded: Boolean,
    onToggleSearch: () -> Unit,
    onOpenSeries: (SeriesSummary) -> Unit,
    onOpenAuthor: (AuthorSummary) -> Unit,
    onOpenCollection: (net.kdhmedia.bobobooks.catalogue.PublicationCollection) -> Unit,
    onCloseCollection: () -> Unit,
    onRetrySeries: () -> Unit,
    onReadBook: (BookSummary) -> Unit,
    onSearch: (String) -> Unit,
    onBucket: (String) -> Unit,
    onDownloadedOnly: (Boolean) -> Unit,
    collectionActions: PublicationCollectionActions,
    onLoadMore: () -> Unit,
    onRetry: () -> Unit,
) {
    Column(Modifier.fillMaxSize()) {
        PublicationControls(state, onGrouping, onLayout, searchExpanded, state.query.isNotBlank() || state.bucket.isNotBlank() || state.downloadedOnly) {
            onToggleSearch()
        }
        MotionVisibility(searchExpanded && state.grouping != PublicationGrouping.Collections) {
            Column {
                PublicationSearch(state, onSearch) { if (searchExpanded) onToggleSearch() }
                if (state.grouping !in setOf(PublicationGrouping.Continue, PublicationGrouping.Collections, PublicationGrouping.Recent)) AlphabetRail(state.bucket, onBucket)
                Row(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 4.dp)) {
                    FilterChip(
                        selected = state.downloadedOnly,
                        onClick = { onDownloadedOnly(!state.downloadedOnly) },
                        label = { Text("Downloaded") },
                    )
                }
            }
        }
        OpeningBanner(state)
        if (state.openError != null) {
            Text(state.openError, modifier = Modifier.padding(horizontal = 20.dp, vertical = 6.dp), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
        }
        when {
            state.grouping == PublicationGrouping.Series && state.series.isEmpty() -> PublicationEmpty("No series were found on this shelf.")
            state.grouping == PublicationGrouping.Authors && state.authors.isEmpty() -> PublicationEmpty("No authors were found on this shelf.")
            publicationGroupingUsesBookEmptyState(state.grouping) && visibleBooks(state).isEmpty() -> PublicationEmpty(if (state.downloadedOnly) "No downloaded books on this shelf." else when (state.grouping) { PublicationGrouping.Continue -> "Books you start will appear here."; PublicationGrouping.Recent -> "No recently added books were found."; else -> "This shelf has no books." })
            state.grouping == PublicationGrouping.Series && state.currentLayout() == PublicationLayout.Covers -> SeriesGrid(state, seriesCoverUrl, authorizationHeader, onOpenSeries, collectionActions.series, onLoadMore, onRetry)
            state.grouping == PublicationGrouping.Series -> SeriesList(state, coverUrl, authorizationHeader, onOpenSeries, onReadBook, collectionActions, onLoadMore, onRetry, onRetrySeries)
            state.grouping == PublicationGrouping.Authors -> AuthorBrowse(state, authorCoverUrl, authorizationHeader, onOpenAuthor, onLoadMore, onRetry)
            state.grouping == PublicationGrouping.Collections -> PublicationCollections(state, coverUrl, authorizationHeader, onOpenCollection, onCloseCollection, onReadBook, collectionActions.book)
            state.currentLayout() == PublicationLayout.Covers -> BookGrid(visibleBooks(state), coverUrl, authorizationHeader, if (state.downloadedOnly) null else state, onReadBook, collectionActions.book, onLoadMore, onRetry)
            else -> BookList(visibleBooks(state), coverUrl, authorizationHeader, if (state.downloadedOnly) null else state, onReadBook, collectionActions.book, onLoadMore, onRetry)
        }
    }
}

internal fun publicationGroupingUsesBookEmptyState(grouping: PublicationGrouping): Boolean =
    grouping !in setOf(PublicationGrouping.Series, PublicationGrouping.Authors, PublicationGrouping.Collections)

@Composable
private fun PublicationSearch(state: LibraryState, onSearch: (String) -> Unit, onDone: () -> Unit) {
    var draft by remember(state.selected?.id, state.grouping) { mutableStateOf(state.query) }
    val focusManager = LocalFocusManager.current
    OutlinedTextField(
        value = draft,
        onValueChange = { draft = it },
        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 4.dp),
        singleLine = true,
        label = { Text(when (state.grouping) { PublicationGrouping.Series -> "Search series"; PublicationGrouping.Authors -> "Search authors"; else -> "Search books" }) },
        leadingIcon = { Icon(Icons.Default.Search, contentDescription = null) },
        trailingIcon = if (draft.isNotEmpty()) {
            {
                IconButton(onClick = {
                    draft = ""
                    onSearch("")
                }) { Icon(Icons.Default.Close, contentDescription = "Clear search") }
            }
        } else null,
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
        keyboardActions = KeyboardActions(onSearch = {
            onSearch(draft)
            focusManager.clearFocus()
            onDone()
        }),
    )
}

@Composable
private fun AlphabetRail(selected: String, onSelect: (String) -> Unit) {
    LazyRow(
        contentPadding = PaddingValues(horizontal = 20.dp, vertical = 4.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        items(listOf("") + listOf("#") + ('A'..'Z').map(Char::toString), key = { if (it.isEmpty()) "all" else it }) { bucket ->
            FilterChip(
                selected = selected == bucket,
                onClick = { onSelect(bucket) },
                label = { Text(if (bucket.isEmpty()) "All" else bucket) },
            )
        }
    }
}

@Composable
private fun PublicationControls(state: LibraryState, onGrouping: (PublicationGrouping) -> Unit, onLayout: (PublicationLayout) -> Unit, searchExpanded: Boolean, filterActive: Boolean, onToggleSearch: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 8.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        PublicationModeTabs(state.grouping, onGrouping, state.currentLayout() == PublicationLayout.Covers, { onLayout(if (state.currentLayout() == PublicationLayout.Covers) PublicationLayout.List else PublicationLayout.Covers) }, Modifier.weight(1f))
        if (state.grouping != PublicationGrouping.Collections) {
            IconButton(onClick = onToggleSearch) {
                Icon(
                    Icons.Default.Search,
                    contentDescription = if (searchExpanded) "Close search and filters" else "Search and filter",
                    tint = if (searchExpanded || filterActive) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}

internal fun publicationGroupingLabel(grouping: PublicationGrouping) = when (grouping) {
    PublicationGrouping.Continue -> "Continue"
    PublicationGrouping.Series -> "Series"
    PublicationGrouping.Authors -> "Authors"
    PublicationGrouping.Collections -> "Collections"
    PublicationGrouping.Books -> "All books"
    PublicationGrouping.Recent -> "Recently added"
}

private fun visibleBooks(state: LibraryState): List<BookSummary> {
    if (!state.downloadedOnly) return state.books
    val query = state.query.trim().lowercase()
    return state.downloadedBooks.asSequence()
        .filter { it.libraryId == state.selected?.id }
        .filter { query.isEmpty() || it.title.lowercase().contains(query) || it.authors.any { author -> author.lowercase().contains(query) } }
        .filter { book ->
            state.bucket.isEmpty() || when (state.bucket) {
                "#" -> book.title.firstOrNull()?.isLetter() != true
                else -> book.title.trim().firstOrNull()?.uppercase() == state.bucket
            }
        }
        .toList()
}

private val PrimaryGroupings = listOf(PublicationGrouping.Continue, PublicationGrouping.Series, PublicationGrouping.Authors, PublicationGrouping.Books, PublicationGrouping.Collections)

/** Discover (what is in progress), Series, Authors, All and Collections as one row of icon tabs, like the web; only the chosen one shows its name. Recently added sits behind the dots. */
@Composable
private fun PublicationModeTabs(selected: PublicationGrouping, onSelect: (PublicationGrouping) -> Unit, covers: Boolean, onToggleLayout: () -> Unit, modifier: Modifier = Modifier) {
    var more by remember { mutableStateOf(false) }
    val shape = androidx.compose.foundation.shape.RoundedCornerShape(16.dp)
    val requesters = remember { PrimaryGroupings.associateWith { androidx.compose.foundation.relocation.BringIntoViewRequester() } }
    // On a narrow screen the row scrolls; keep the chosen pill fully in view.
    androidx.compose.runtime.LaunchedEffect(selected) { requesters[selected]?.bringIntoView() }
    Row(
        modifier.clip(shape).background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = .45f))
            .border(androidx.compose.foundation.BorderStroke(1.dp, MaterialTheme.colorScheme.outline.copy(alpha = .22f)), shape)
            .padding(4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(Modifier.weight(1f, fill = false).horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
            PrimaryGroupings.forEach { grouping ->
                val on = grouping == selected
                Row(
                    Modifier.clip(androidx.compose.foundation.shape.RoundedCornerShape(12.dp))
                        .bringIntoViewRequester(requesters.getValue(grouping))
                        .background(if (on) MaterialTheme.colorScheme.primaryContainer else Color.Transparent)
                        .selectable(on, role = androidx.compose.ui.semantics.Role.Tab) { onSelect(grouping) }
                        .padding(horizontal = 10.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    val tint = if (on) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                    Icon(publicationGroupingIcon(grouping), publicationTabLabel(grouping), Modifier.size(22.dp), tint = tint)
                    if (on) Text(publicationTabLabel(grouping), Modifier.padding(start = 6.dp), style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold, color = tint, maxLines = 1)
                }
            }
        }
        Box {
            IconButton(onClick = { more = true }, Modifier.size(36.dp)) {
                Icon(Icons.Default.MoreVert, "More browse options", tint = if (selected !in PrimaryGroupings) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant)
            }
            androidx.compose.material3.DropdownMenu(more, { more = false }) {
                listOf(PublicationGrouping.Recent).forEach { grouping ->
                    androidx.compose.material3.DropdownMenuItem(text = { Text(publicationGroupingLabel(grouping)) }, onClick = { more = false; onSelect(grouping) })
                }
                androidx.compose.material3.HorizontalDivider()
                androidx.compose.material3.DropdownMenuItem(text = { Text(if (covers) "Show as list" else "Show covers") }, onClick = { more = false; onToggleLayout() })
            }
        }
    }
}

internal fun publicationTabLabel(grouping: PublicationGrouping) = when (grouping) {
    PublicationGrouping.Continue -> "Discover"
    PublicationGrouping.Books -> "All"
    else -> publicationGroupingLabel(grouping)
}

private fun publicationGroupingIcon(grouping: PublicationGrouping) = when (grouping) {
    PublicationGrouping.Continue -> androidx.compose.material.icons.Icons.Outlined.AutoAwesome
    PublicationGrouping.Series -> androidx.compose.material.icons.Icons.Outlined.Layers
    PublicationGrouping.Authors -> androidx.compose.material.icons.Icons.Outlined.Person
    PublicationGrouping.Books -> androidx.compose.material.icons.Icons.Outlined.GridView
    PublicationGrouping.Collections -> androidx.compose.material.icons.Icons.Outlined.FolderOpen
    PublicationGrouping.Recent -> androidx.compose.material.icons.Icons.Outlined.Schedule
}
