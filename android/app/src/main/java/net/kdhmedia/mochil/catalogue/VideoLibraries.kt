package net.kdhmedia.mochil.catalogue

import android.content.Context
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import net.kdhmedia.mochil.jellyfin.JELLYFIN_LIBRARY_PREFIX
import net.kdhmedia.mochil.jellyfin.JellyfinLibraryRegistry

/**
 * The video libraries this device carries on its own — today only Jellyfin — folded into the shelf the rail draws.
 *
 * Kept out of [LibraryViewModel] so the merge rule lives in one place: the server's libraries keep their order and the
 * device's own rows follow them, because a rail that reshuffled when a video server answered would move the book the
 * reader was about to tap.
 */
internal class VideoLibraries(
    context: Context,
    private val visible: (List<LibrarySummary>) -> List<LibrarySummary>,
    private val registry: JellyfinLibraryRegistry = JellyfinLibraryRegistry(context),
) {

    /** What the rail shows for the device's own video servers, readable before any network call. */
    fun libraries(): List<LibrarySummary> = registry.libraries()

    /** The server's shelf with the device's rows appended. */
    fun compose(server: List<LibrarySummary>): List<LibrarySummary> {
        val local = registry.libraries()
        return if (local.isEmpty()) server else server + local
    }

    /**
     * Ask every video server again and hand back a shelf to draw, or null when the rail would not change.
     *
     * Blocking network calls: run it off the main thread. A server that is off the network answers with its last known
     * rows, so a failed refresh is not a reason to change the rail at all.
     *
     * The comparison is against the [current] shelf, not against what the registry held a moment ago: the two differ
     * exactly when this device learnt about a server or a library after the rail was last drawn — signing in from
     * Settings, deleting a connection — and answering null there left the rail short until the app restarted.
     */
    fun refresh(current: List<LibrarySummary>): Pair<List<LibrarySummary>, List<LibrarySummary>>? {
        registry.refreshAll()
        val after = libraries()
        val serverOnly = current.filterNot { it.id.startsWith(JELLYFIN_LIBRARY_PREFIX) }
        val all = serverOnly + after
        if (all == current) return null
        return all to (serverOnly + visible(after))
    }
}

/**
 * [refresh] on its own dispatcher, written back through the view model's own state setter on the main thread, so the
 * view model never touches network I/O itself.
 */
internal fun VideoLibraries.refreshInto(
    scope: CoroutineScope,
    current: () -> List<LibrarySummary>,
    update: (LibraryState.() -> LibraryState) -> Unit,
) {
    scope.launch(Dispatchers.IO) {
        val merged = refresh(current()) ?: return@launch
        withContext(Dispatchers.Main.immediate) {
            update { copy(allLibraries = merged.first, libraries = merged.second) }
        }
    }
}

/** Everything one shelf answer decides, read once so the view model does not repeat the navigation lookups. */
internal data class ShelfAnswer(
    val all: List<LibrarySummary>,
    val visible: List<LibrarySummary>,
    val selected: LibrarySummary?,
    val grouping: PublicationGrouping,
    val sort: String,
    val seriesLayout: PublicationLayout,
    val booksLayout: PublicationLayout,
)

/** The server's libraries composed with this device's video servers, in the order the rail draws them. */
internal class LibraryShelf(
    private val navigation: LibraryNavigationStore,
    private val visibility: LibraryVisibilityStore,
    private val video: VideoLibraries,
) {
    fun answer(server: List<LibrarySummary>): ShelfAnswer {
        val all = video.compose(server)
        val visible = visibility.filter(all)
        return ShelfAnswer(
            all = all,
            visible = visible,
            selected = navigation.selected(visible),
            grouping = navigation.grouping(visibility.deviceClass),
            sort = navigation.sort(),
            seriesLayout = navigation.seriesLayout(),
            booksLayout = navigation.booksLayout(),
        )
    }
}
