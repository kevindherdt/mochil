package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.gestures.snapping.rememberSnapFlingBehavior
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Cloud
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.Alignment
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import net.kdhmedia.bobobooks.catalogue.LibrarySummary

/** A one-row, virtualized library viewport for touch devices. */
@Composable
internal fun MobileLibraryRail(
    libraries: List<LibrarySummary>,
    selectedLibrary: LibrarySummary?,
    destination: MobileShellDestination,
    onOpenHome: () -> Unit,
    showSaved: Boolean,
    showSources: Boolean,
    onOpenSaved: () -> Unit,
    onOpenSources: () -> Unit,
    onOpenSettings: () -> Unit,
    onSelectLibrary: (LibrarySummary) -> Unit,
) {
    val state = rememberLazyListState()
    val chipColors = FilterChipDefaults.filterChipColors(
        labelColor = MaterialTheme.colorScheme.onSurface,
        selectedLabelColor = MaterialTheme.colorScheme.onSurface,
        iconColor = MaterialTheme.colorScheme.onSurface,
        selectedLeadingIconColor = MaterialTheme.colorScheme.onSurface,
        containerColor = MaterialTheme.colorScheme.background,
        selectedContainerColor = MaterialTheme.colorScheme.primaryContainer,
    )
    val still = net.kdhmedia.bobobooks.ui.theme.LocalReduceMotion.current
    val selectedIndex = mobileRailSelectedIndex(destination, selectedLibrary?.id, libraries, showSaved, showSources)
    LaunchedEffect(selectedIndex, libraries.size) {
        if (selectedIndex >= 0 && state.layoutInfo.visibleItemsInfo.none { it.index == selectedIndex })
            state.scrollTo((selectedIndex - 1).coerceAtLeast(0), still)
    }
    Box(Modifier.fillMaxWidth().height(MOBILE_LIBRARY_RAIL_HEIGHT)) {
        LazyRow(
            modifier = Modifier.fillMaxWidth(),
            state = state,
            flingBehavior = rememberSnapFlingBehavior(state),
            contentPadding = PaddingValues(vertical = 12.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            item("home") { FilterChip(selected = destination == MobileShellDestination.Home, onClick = onOpenHome, label = { Text("Home") }, leadingIcon = { Icon(Icons.Default.Home, null) }, colors = chipColors) }
            items(libraries, key = LibrarySummary::id) { library ->
                FilterChip(
                    selected = isRailLibrarySelected(destination, selectedLibrary?.id, library.id),
                    onClick = { onSelectLibrary(library) },
                    label = { Text(library.name, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                    colors = chipColors,
                )
            }
            if (showSaved) item("saved") { FilterChip(selected = destination == MobileShellDestination.Saved, onClick = onOpenSaved, label = { Text("Saved") }, leadingIcon = { Icon(Icons.Default.Bookmark, null) }, colors = chipColors) }
            if (showSources) item("sources") { FilterChip(selected = destination == MobileShellDestination.Sources, onClick = onOpenSources, label = { Text("Sources") }, leadingIcon = { Icon(Icons.Outlined.Cloud, null) }, colors = chipColors) }
            item("settings") { FilterChip(selected = destination == MobileShellDestination.Settings, onClick = onOpenSettings, label = { Text("Settings") }, leadingIcon = { Icon(Icons.Default.Settings, null) }, colors = chipColors) }
        }
        if (state.canScrollForward) Box(
            Modifier.align(Alignment.CenterEnd).fillMaxHeight().width(28.dp).background(
                Brush.horizontalGradient(listOf(Color.Transparent, MaterialTheme.colorScheme.background)),
            ),
        )
    }
}

internal val MOBILE_LIBRARY_RAIL_HEIGHT = 56.dp
internal val MOBILE_CONTENT_GUTTER = 16.dp

internal fun isRailLibrarySelected(destination: MobileShellDestination, selectedLibraryId: String?, libraryId: String): Boolean =
    destination == MobileShellDestination.Library && libraryId == selectedLibraryId

internal fun mobileRailSelectedIndex(destination: MobileShellDestination, selectedLibraryId: String?, libraries: List<LibrarySummary>, showSaved: Boolean, showSources: Boolean): Int = when (destination) {
    MobileShellDestination.Home -> 0
    MobileShellDestination.Library -> libraries.indexOfFirst { it.id == selectedLibraryId }.takeIf { it >= 0 }?.plus(1) ?: -1
    MobileShellDestination.Saved -> if (showSaved) libraries.size + 1 else -1
    MobileShellDestination.Sources -> if (showSources) libraries.size + 1 + (if (showSaved) 1 else 0) else -1
    MobileShellDestination.Settings -> libraries.size + 1 + (if (showSaved) 1 else 0) + (if (showSources) 1 else 0)
}
