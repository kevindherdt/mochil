package net.kdhmedia.mochil.catalogue

import android.content.Context
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.update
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
        val local = libraries()
        return if (local.isEmpty()) server else server + local
    }

    /**
     * Ask every video server again. Blocking network calls: run it off the main thread.
     *
     * A server that is off the network answers with its last known rows, so a failed refresh is not a reason to change
     * the rail at all: the shelf is composed afterwards, from what the registry holds by then.
     */
    fun refreshAll() = registry.refreshAll()

    /**
     * The shelf a summary refresh draws: the server has just answered [server], and this device's own rows are folded
     * back in through the same compose step a cold start uses. Assigning the server's list straight into the rail
     * dropped every `jellyfin:*` row, so a return from the player emptied it until the app restarted.
     */
    fun afterSummaries(server: List<LibrarySummary>): Pair<List<LibrarySummary>, List<LibrarySummary>> {
        val all = compose(server)
        return all to visible(all)
    }

    /**
     * The shelf after this device learnt about a video server — signed in, signed out or re-listed — with no network
     * call: the rows already on screen minus the device's own, composed again with what the registry holds now.
     */
    fun recompose(current: List<LibrarySummary>): Pair<List<LibrarySummary>, List<LibrarySummary>> {
        val all = compose(serverRowsOf(current))
        return all to visible(all)
    }

    /** The rail without this device's own rows: what the server itself answered, in the order it answered. */
    fun serverRowsOf(shelf: List<LibrarySummary>): List<LibrarySummary> =
        shelf.filterNot { it.id.startsWith(JELLYFIN_LIBRARY_PREFIX) }
}

/**
 * The rail after this device's own video servers changed, or this state itself when nothing moved.
 *
 * Called on the main thread from the shelf's view model; the rows come from disk, which the registry has just written.
 */
internal fun LibraryState.afterDeviceLibraryChange(video: VideoLibraries): LibraryState {
    // The first shelf request composes the whole rail when it lands; until then there is nothing to fold into. Only that
    // cold-start window is skipped: a first-page load after the rail is drawn must still take the new rows, because the
    // tick is consumed and nothing else composes while the load is in flight.
    if (initialLoading && allLibraries.isEmpty()) return this
    val (all, sourceVisible) = video.recompose(allLibraries)
    val after = withDeviceLibraries(all, sourceVisible)
    return if (after.allLibraries == allLibraries && after.libraries == libraries &&
        after.visibleSourceLibraries == visibleSourceLibraries && after.selected?.id == selected?.id
    ) this else after
}

/**
 * Keeps the rail in step with a sign-in or sign-out made on another screen's view model — Settings owns the connection,
 * [LibraryViewModel] draws the rail — because a restart was otherwise the only way to see the new rows.
 *
 * [load] runs when the change took the selected row off the rail: the shelf it held is gone, and tapping the row that
 * replaced it is a no-op because it is already selected.
 */
internal fun CoroutineScope.followDeviceLibraries(
    video: VideoLibraries,
    current: () -> LibraryState,
    update: (LibraryState.() -> LibraryState) -> Unit,
    load: (LibrarySummary) -> Unit,
) {
    launch {
        DeviceLibraryEvents.revision.drop(1).collect {
            val before = current()
            val after = before.afterDeviceLibraryChange(video)
            if (after == before) return@collect
            // Only the rail is written back: the state read inside the transform may have moved on (a finished
            // download, the layout listener) and writing the snapshot taken above would revert it.
            update { withDeviceLibraries(after.allLibraries, after.visibleSourceLibraries) }
            val selected = after.selected ?: return@collect
            // Only a row that is no publication library can be taken away from under a selection — a video server is
            // never the shelf that is being read — so no group request is left in flight for the shelf being replaced.
            if (selected.id != before.selected?.id && !after.offlineOnly && selected.isPublicationLibrary()) load(selected)
        }
    }
}

/**
 * A tick after this device's own video libraries changed, so the rail can be composed again.
 *
 * A process-wide object because the two sides never share a view model: the settings screen owns the connection and
 * [LibraryViewModel] draws the rail. Without it the rail kept the shelf it was composed with before the sign-in and
 * only a restart showed the new server's libraries.
 */
internal object DeviceLibraryEvents {
    private val mutableRevision = MutableStateFlow(0L)
    val revision: StateFlow<Long> = mutableRevision.asStateFlow()

    fun changed() = mutableRevision.update { it + 1 }
}

/**
 * [refreshAll] on its own dispatcher, then composed and written back on the main thread.
 *
 * The compose step runs against the shelf the writer is holding, not against a copy read before the servers answered: a
 * sign-in that lands during the call is drawn by its own tick, and writing an older snapshot over it lost the new rows
 * for good because their tick had already been consumed.
 */
internal fun VideoLibraries.refreshInto(
    scope: CoroutineScope,
    update: (LibraryState.() -> LibraryState) -> Unit,
) {
    scope.launch(Dispatchers.IO) {
        refreshAll()
        withContext(Dispatchers.Main.immediate) {
            update {
                // The first shelf request composes the whole rail when it lands; until then there is nothing to fold into.
                if (initialLoading) return@update this
                val (all, sourceVisible) = afterSummaries(serverRowsOf(allLibraries))
                if (all == allLibraries) this else withDeviceLibraries(all, sourceVisible)
            }
        }
    }
}

/** Everything one shelf answer decides, read once so the view model does not repeat the navigation lookups. */
internal data class ShelfAnswer(
    val all: List<LibrarySummary>,
    /** The rail: visibility-filtered source libraries with connected Jellyfin views grouped per connection. */
    val visible: List<LibrarySummary>,
    /** Visibility-filtered source libraries before connected grouping (the hub's catalogs). */
    val visibleSource: List<LibrarySummary>,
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
        val sourceVisible = visibility.filter(all)
        val rail = groupConnectedLibraries(sourceVisible)
        return ShelfAnswer(
            all = all,
            visible = rail,
            visibleSource = sourceVisible,
            selected = navigation.selected(rail),
            grouping = navigation.grouping(visibility.deviceClass),
            sort = navigation.sort(),
            seriesLayout = navigation.seriesLayout(),
            booksLayout = navigation.booksLayout(),
        )
    }
}
