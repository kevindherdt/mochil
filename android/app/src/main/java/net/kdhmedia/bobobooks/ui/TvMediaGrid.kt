package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.border
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.background
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyGridScope
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.lazy.grid.LazyGridState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.scale
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import kotlinx.coroutines.flow.distinctUntilChanged

/** Width over height of the artwork a card shows; cards fill their grid cell and keep the artwork's own shape. */
internal enum class TvArtworkRatio(val aspect: Float) {
    Portrait(2f / 3f), Square(1f), Landscape(16f / 9f),
}

/** Lets the library screen hand focus to the first card once content has loaded. */
internal val LocalTvContentFocus = androidx.compose.runtime.staticCompositionLocalOf<FocusRequester?> { null }

@Composable
internal fun TvMediaGrid(paging: TvPagingState? = null, minColumnWidth: Dp = 120.dp, positionKey: String = "default", positions: TvGridPositionStore? = null, content: LazyGridScope.() -> Unit) {
    val restored = positions?.get(positionKey)
    val gridState = remember(positionKey) { LazyGridState(restored?.index ?: 0, restored?.offset ?: 0) }
    DisposableEffect(positionKey, gridState, positions) {
        onDispose { positions?.put(positionKey, gridState.firstVisibleItemIndex, gridState.firstVisibleItemScrollOffset) }
    }
    LaunchedEffect(gridState, paging?.hasNextPage, paging?.loading) {
        val currentPaging = paging ?: return@LaunchedEffect
        snapshotFlow {
            val layout = gridState.layoutInfo
            layout.totalItemsCount to (layout.visibleItemsInfo.lastOrNull()?.index ?: -1)
        }.distinctUntilChanged().collect { (total, lastVisible) ->
            if (shouldLoadTvPage(total, lastVisible, currentPaging.hasNextPage, currentPaging.loading)) currentPaging.onLoadNextPage()
        }
    }
    LazyVerticalGrid(
        columns = GridCells.Adaptive(minColumnWidth),
        state = gridState,
        modifier = Modifier.fillMaxSize().then(LocalTvContentFocus.current?.let { Modifier.focusRequester(it) } ?: Modifier).focusRestorer().focusGroup(),
        contentPadding = PaddingValues(start = 40.dp, end = 40.dp, top = 8.dp, bottom = 80.dp),
        horizontalArrangement = Arrangement.spacedBy(16.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        content()
        if (paging?.error != null) item("paging-error", span = { GridItemSpan(maxLineSpan) }, contentType = "paging-error") {
            Column(Modifier.fillMaxWidth().padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(paging.error, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Button(onClick = paging.onRetry, modifier = Modifier.tvFocusBorder()) { Text("Retry") }
            }
        } else if (paging?.loading == true) item("paging-progress", contentType = "paging-progress") {
            AccessibleLoadingIndicator("Loading more items", Modifier.height(220.dp), size = 28.dp)
        }
    }
}

internal data class TvGridPosition(val index: Int, val offset: Int, val focusedItemKey: String? = null)

internal data class TvGridFocusIdentity(
    val routeKey: String,
    val itemKey: String,
    val positions: TvGridPositionStore,
)

internal class TvGridPositionStore(private val maximumEntries: Int = 96) {
    init { require(maximumEntries > 0) }
    private val values = LinkedHashMap<String, TvGridPosition>(maximumEntries, 0.75f, true)
    fun get(key: String): TvGridPosition? = values[key]
    fun put(key: String, index: Int, offset: Int) {
        values[key] = TvGridPosition(index.coerceAtLeast(0), offset.coerceAtLeast(0), values[key]?.focusedItemKey)
        trim()
    }
    fun focus(key: String, itemKey: String) {
        val current = values[key] ?: TvGridPosition(0, 0)
        values[key] = current.copy(focusedItemKey = itemKey)
        trim()
    }
    fun hasFocus(key: String): Boolean = !values[key]?.focusedItemKey.isNullOrBlank()
    fun focusedItem(key: String): String? = values[key]?.focusedItemKey
    private fun trim() {
        while (values.size > maximumEntries) values.remove(values.entries.first().key)
    }
}

internal data class TvGridRouteKey(
    val libraryId: String,
    val browseMode: String,
    val layout: String,
    val hierarchy: String,
    val sort: String,
    val filter: String,
    val query: String,
    val bucket: String,
) {
    fun stableKey(): String = listOf(libraryId, browseMode, layout, hierarchy, sort, filter, query, bucket)
        .joinToString("|") { "${it.length}:$it" }
}

@Composable
internal fun TvWideMediaCard(
    title: String,
    subtitle: String,
    artwork: String,
    authorizationHeader: String?,
    onClick: () -> Unit,
    progress: Float = 0f,
    completed: Boolean = false,
    active: Boolean = false,
    onLongClick: (() -> Unit)? = null,
    focusIdentity: TvGridFocusIdentity? = null,
    onFocused: () -> Unit = {},
) {
    var focused by remember { mutableStateOf(false) }
    val focusRequester = remember(focusIdentity?.routeKey, focusIdentity?.itemKey) { FocusRequester() }
    val restoreFocus = focusIdentity?.let { it.positions.get(it.routeKey)?.focusedItemKey == it.itemKey } == true
    if (restoreFocus) focusIdentity.let { identity ->
        LaunchedEffect(identity.routeKey, identity.itemKey) { focusRequester.requestFocus() }
    }
    val shape = RoundedCornerShape(14.dp)
    Card(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth().height(70.dp)
            .tvRemoteLongPress(onLongClick != null) { onLongClick?.invoke() }
            .then(if (focused) Modifier.scale(TV_CARD_FOCUS_SCALE).zIndex(1f) else Modifier)
            .then(if (focusIdentity != null) Modifier.focusRequester(focusRequester) else Modifier)
            .onFocusChanged {
                focused = it.isFocused
                if (it.isFocused) {
                    focusIdentity?.let { identity -> identity.positions.focus(identity.routeKey, identity.itemKey) }
                    onFocused()
                }
            }
            .then(if (focused) Modifier.border(3.dp, MaterialTheme.colorScheme.primary, shape) else Modifier),
        shape = shape,
        colors = CardDefaults.cardColors(containerColor = when {
            focused -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = .62f)
            active -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = .3f)
            else -> MaterialTheme.colorScheme.surface
        }),
    ) {
        Row(Modifier.fillMaxSize(), verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.width(70.dp).height(70.dp)) {
                AuthenticatedArtwork(artwork, authorizationHeader, title, Modifier.fillMaxSize(), cornerRadius = 0.dp)
                if (progress > 0f || completed) LinearProgressIndicator(
                    progress = { if (completed) 1f else progress.coerceIn(0f, 1f) },
                    modifier = Modifier.fillMaxWidth().height(4.dp).align(Alignment.BottomCenter),
                )
            }
            Column(Modifier.weight(1f).padding(horizontal = 10.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Text(subtitle, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}

@Composable
internal fun TvMediaCard(
    title: String,
    subtitle: String,
    artwork: String,
    authorizationHeader: String?,
    ratio: TvArtworkRatio,
    onClick: () -> Unit,
    progress: Float = 0f,
    completed: Boolean = false,
    onLongClick: (() -> Unit)? = null,
    focusIdentity: TvGridFocusIdentity? = null,
    onFocused: () -> Unit = {},
) {
    var focused by remember { mutableStateOf(false) }
    val focusRequester = remember(focusIdentity?.routeKey, focusIdentity?.itemKey) { FocusRequester() }
    val restoreFocus = focusIdentity?.let { it.positions.get(it.routeKey)?.focusedItemKey == it.itemKey } == true
    if (restoreFocus) focusIdentity.let { identity ->
        LaunchedEffect(identity.routeKey, identity.itemKey) { focusRequester.requestFocus() }
    }
    val shape = RoundedCornerShape(14.dp)
    // Art first: the poster is the card, and the title rides on a soft shade over its foot, like the other TV media apps.
    Card(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth()
            .tvRemoteLongPress(onLongClick != null) { onLongClick?.invoke() }
            .then(if (focusIdentity != null) Modifier.focusRequester(focusRequester) else Modifier)
            .onFocusChanged {
                focused = it.isFocused
                if (it.isFocused) {
                    focusIdentity?.let { identity -> identity.positions.focus(identity.routeKey, identity.itemKey) }
                    onFocused()
                }
            }
            .tvFocusVisual(focused, shape, focusedScale = 1.06f),
        shape = shape,
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
    ) {
        Box(Modifier.fillMaxWidth().aspectRatio(ratio.aspect)) {
            AuthenticatedArtwork(artwork, authorizationHeader, title, Modifier.fillMaxSize(), cornerRadius = 0.dp)
            Box(Modifier.align(Alignment.BottomCenter).fillMaxWidth().fillMaxHeight(.5f).background(Brush.verticalGradient(listOf(Color.Transparent, Color.Black.copy(alpha = .82f)))))
            Column(Modifier.align(Alignment.BottomStart).padding(start = 10.dp, end = 10.dp, bottom = if (progress > 0f || completed) 12.dp else 8.dp), verticalArrangement = Arrangement.spacedBy(1.dp)) {
                Text(title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold, color = Color.White, maxLines = 2, overflow = TextOverflow.Ellipsis)
                if (subtitle.isNotBlank()) Text(subtitle, style = MaterialTheme.typography.bodySmall, color = Color.White.copy(alpha = .78f), maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            if (progress > 0f || completed) LinearProgressIndicator(
                progress = { if (completed) 1f else progress.coerceIn(0f, 1f) },
                modifier = Modifier.fillMaxWidth().height(5.dp).align(Alignment.BottomCenter),
            )
            if (completed) Surface(Modifier.align(Alignment.TopEnd).padding(8.dp).size(28.dp), shape = androidx.compose.foundation.shape.CircleShape, color = MaterialTheme.colorScheme.primary) {
                Icon(Icons.Default.Check, contentDescription = "Finished", tint = MaterialTheme.colorScheme.onPrimary, modifier = Modifier.padding(5.dp))
            }
        }
    }
}
