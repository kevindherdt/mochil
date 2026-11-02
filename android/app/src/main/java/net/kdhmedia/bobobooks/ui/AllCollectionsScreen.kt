package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import net.kdhmedia.bobobooks.catalogue.LibraryState
import net.kdhmedia.bobobooks.catalogue.PublicationCollection
import net.kdhmedia.bobobooks.catalogue.PublicationLayout

/**
 * Every collection from every library in one place, each marked with the icon and colour of the library it belongs to.
 * Opening one goes into that library's collection, so reading, adding and removing work exactly as they do there.
 */
@Composable
internal fun AllCollectionsScreen(
    state: LibraryState,
    collectionCoverUrl: (PublicationCollection) -> String?,
    header: String?,
    onLoad: () -> Unit,
    onOpen: (PublicationCollection) -> Unit,
) {
    LaunchedEffect(Unit) { onLoad() }
    val libraries = state.libraries.associateBy { it.id }
    when {
        state.allCollections.isEmpty() && state.allCollectionsLoading -> AccessibleLoadingIndicator("Loading collections", Modifier.fillMaxSize())
        state.allCollections.isEmpty() && state.allCollectionsError != null -> InlineError(state.allCollectionsError, onLoad)
        state.allCollections.isEmpty() -> PublicationEmpty("No collections yet. Long-press a book or series to create one.")
        else -> Box(Modifier.fillMaxSize()) {
            CollectionIndex(
                state.allCollections,
                state.seriesLayout == PublicationLayout.Covers,
                collectionCoverUrl, header, onOpen,
                libraryOf = { libraries[it.libraryId] },
            )
        }
    }
}
