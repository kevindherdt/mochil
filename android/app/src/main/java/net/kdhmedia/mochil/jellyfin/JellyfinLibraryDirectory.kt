package net.kdhmedia.mochil.jellyfin

import android.content.Context
import net.kdhmedia.mochil.catalogue.LibrarySummary
import org.json.JSONArray
import org.json.JSONObject

/** One library a Jellyfin user can see. `collectionType` is Jellyfin's own word for what is inside. */
internal data class JellyfinView(
    val id: String,
    val name: String,
    val collectionType: String?,
    val itemCount: Int = 0,
)

internal const val JELLYFIN_LIBRARY_PREFIX = "jellyfin:"

/**
 * The rail kind for a whole connection.
 *
 * A server exposes one library per catalog, so the rail entry cannot be a catalogue
 * itself: its screen is the list of catalogs, each of which opens the ordinary video grid under its own id.
 */
internal const val JELLYFIN_CONNECTION_KIND = "video"

/** `jellyfin:{connectionId}:{viewId}` — the shape [net.kdhmedia.mochil.video.source.videoSourceKeyFor] parses back. */
internal fun jellyfinLibraryId(connectionId: String, viewId: String): String =
    "$JELLYFIN_LIBRARY_PREFIX$connectionId:$viewId"

/** `jellyfin:{connectionId}` — the single rail entry a server contributes, whatever it exposes. */
internal fun jellyfinConnectionLibraryId(connectionId: String): String =
    "$JELLYFIN_LIBRARY_PREFIX$connectionId"

/**
 * True for a rail entry that stands for a whole server rather than for one catalog.
 *
 * A catalog id carries a second colon (`jellyfin:{connection}:{view}`); a connection id does not. Video screens use
 * this to know there is nothing to query: the entry's screen is the catalog list the directory already holds.
 */
internal fun jellyfinIsConnectionLibrary(libraryId: String): Boolean {
    if (!libraryId.startsWith(JELLYFIN_LIBRARY_PREFIX)) return false
    val rest = libraryId.removePrefix(JELLYFIN_LIBRARY_PREFIX)
    return rest.isNotEmpty() && !rest.contains(':')
}

/** The connection id inside a [jellyfinConnectionLibraryId]; anything else is returned unchanged. */
internal fun jellyfinConnectionIdOf(libraryId: String): String = libraryId.removePrefix(JELLYFIN_LIBRARY_PREFIX)

/**
 * Where a view is drawn on its server's browse screen, or null when the app has no screen for it.
 *
 * This is the whole classifier: it reads the server's own `CollectionType`, and
 * never guesses from a view's name or contents.
 */
internal sealed interface JellyfinSectionKey {
    /** One of the server's groups, drawn in the screen's fixed order. */
    data class Group(val title: String) : JellyfinSectionKey

    /** A mixed catalog: the server gave no `CollectionType`, so it stands under its own name. */
    data object OwnName : JellyfinSectionKey
}

internal const val JELLYFIN_SECTION_MOVIES = "Movies"
internal const val JELLYFIN_SECTION_SERIES = "Series"
internal const val JELLYFIN_SECTION_COLLECTIONS = "Collections"

/**
 * The group a view's `CollectionType` belongs to.
 *
 * Music, books and photo libraries map to nothing on purpose: their rows would open an empty video grid, which reads
 * as a broken server rather than an unbuilt feature.
 *
 * `boxsets` is a real group: its entries are `BoxSet` folders (`contentItemType()`), which the grid lists because its
 * request asks for them (`JELLYFIN_ITEM_TYPES`). A folder has no stream, so opening one lists its members under
 * `ParentId=<boxset id>` in the same grid; see [jellyfinCatalogKind] and `VideoViewModel.openCollection`.
 */
internal fun jellyfinSectionKey(collectionType: String?): JellyfinSectionKey? =
    when (collectionType?.trim()?.lowercase()) {
        "movies" -> JellyfinSectionKey.Group(JELLYFIN_SECTION_MOVIES)
        "tvshows" -> JellyfinSectionKey.Group(JELLYFIN_SECTION_SERIES)
        "boxsets" -> JellyfinSectionKey.Group(JELLYFIN_SECTION_COLLECTIONS)
        null, "" -> JellyfinSectionKey.OwnName
        else -> null
    }

/**
 * The kind a catalog opens with: a series catalog browses shows first, every other catalog is a grid of items.
 *
 * These are two different screens rather than two filters. A `boxsets` catalog lands in the item grid like a films
 * catalog, which is also the grid a collection's members are listed in; only a view that [jellyfinSectionKey] gives a
 * screen ever reaches this.
 */
internal fun jellyfinCatalogKind(collectionType: String?): String =
    if (collectionType?.trim()?.lowercase() == "tvshows") "tv" else "movies"

/**
 * The grid library id a folder card opens into: the same `jellyfin:<connection>:<view>` shape, with the folder's own
 * item id as the final segment. That segment is what the item request sends as `ParentId`, and keeping the connection
 * segment means the member list resolves to the same source as the catalog it was opened from.
 */
internal fun jellyfinCollectionLibraryId(catalogLibraryId: String, itemId: String): String {
    if (itemId.startsWith(JELLYFIN_LIBRARY_PREFIX)) return itemId
    if (!catalogLibraryId.startsWith(JELLYFIN_LIBRARY_PREFIX)) return itemId
    val rest = catalogLibraryId.removePrefix(JELLYFIN_LIBRARY_PREFIX)
    val connectionId = rest.substringBefore(':')
    if (connectionId.isEmpty()) return itemId
    return jellyfinLibraryId(connectionId, itemId)
}

/** How many of a server's views the app has no screen for, so the settings row can say so once. */
internal fun jellyfinDroppedLibraries(views: List<JellyfinView>): Int =
    views.count { jellyfinSectionKey(it.collectionType) == null }

/** The views a connection's browse screen can draw, in the order the server listed them. */
internal fun jellyfinDrawableViews(views: List<JellyfinView>): List<JellyfinView> =
    views
        .filter { it.id.isNotBlank() && it.name.isNotBlank() && jellyfinSectionKey(it.collectionType) != null }
        .distinctBy { it.id }

/**
 * The one rail entry a connection contributes, named after the connection, or none.
 *
 * None when the server exposes nothing the app can browse: an entry that opens an empty screen is worse than no entry.
 */
internal fun jellyfinLibraries(connection: JellyfinConnection, views: List<JellyfinView>): List<LibrarySummary> {
    val drawable = jellyfinDrawableViews(views)
    if (drawable.isEmpty()) return emptyList()
    return listOf(
        LibrarySummary(
            id = jellyfinConnectionLibraryId(connection.id),
            name = connection.name,
            kind = JELLYFIN_CONNECTION_KIND,
            count = drawable.size,
        ),
    )
}

/**
 * The Jellyfin servers the rail shows, kept on the device so a phone that boots without a network still lists the
 * last known servers instead of an empty shelf.
 *
 * A server's entry and the catalogs inside it are stored together: the rail draws the entry, its screen draws the
 * rows, and neither can then describe a server the other has not heard of. Kept apart from the server's own library
 * directory on purpose — signing out of a Jellyfin server must remove exactly that server's entry, and nothing else
 * can overwrite it.
 */
internal class JellyfinLibraryDirectory(context: Context) {
    private val preferences = context.getSharedPreferences("jellyfin_libraries", Context.MODE_PRIVATE)

    fun libraries(): List<LibrarySummary> = synchronized(lock) { decode().map { it.summary } }

    /** The catalogs one connection last offered, in the server's own order. */
    fun views(connectionId: String): List<JellyfinView> = synchronized(lock) {
        decode().firstOrNull { it.summary.id == jellyfinConnectionLibraryId(connectionId) }?.views.orEmpty()
    }

    /** Replaces one connection's entry — its rail row and the catalogs inside it — and leaves every other server alone. */
    fun save(connection: JellyfinConnection, views: List<JellyfinView>) {
        synchronized(lock) {
            val drawable = jellyfinDrawableViews(views)
            val id = jellyfinConnectionLibraryId(connection.id)
            val others = decode().filterNot { it.summary.id == id }
            val entry = jellyfinLibraries(connection, drawable).firstOrNull()?.let { Entry(it, drawable) }
            preferences.edit().putString(KEY, encode(others + listOfNotNull(entry))).apply()
        }
    }

    fun remove(connectionId: String) {
        synchronized(lock) {
            val id = jellyfinConnectionLibraryId(connectionId)
            preferences.edit()
                .putString(KEY, encode(decode().filterNot { it.summary.id == id }))
                .remove(droppedKey(connectionId))
                .apply()
        }
    }

    /** Libraries this server has that the app cannot show yet, from the last good refresh. */
    fun dropped(connectionId: String): Int = synchronized(lock) { preferences.getInt(droppedKey(connectionId), 0) }

    fun saveDropped(connectionId: String, dropped: Int) {
        synchronized(lock) { preferences.edit().putInt(droppedKey(connectionId), dropped).apply() }
    }

    private fun droppedKey(connectionId: String) = "dropped:$connectionId"

    private data class Entry(val summary: LibrarySummary, val views: List<JellyfinView>)

    private fun encode(entries: List<Entry>): String = JSONArray().apply {
        entries.forEach { entry ->
            put(
                JSONObject()
                    .put("id", entry.summary.id)
                    .put("name", entry.summary.name)
                    .put("kind", entry.summary.kind)
                    .put("count", entry.summary.count)
                    .put("views", JSONArray().apply {
                        entry.views.forEach { view ->
                            put(
                                JSONObject()
                                    .put("id", view.id)
                                    .put("name", view.name)
                                    .apply { view.collectionType?.let { put("collectionType", it) } }
                                    .put("count", view.itemCount),
                            )
                        }
                    }),
            )
        }
    }.toString()

    private fun decode(): List<Entry> = runCatching {
        val values = JSONArray(preferences.getString(KEY, null) ?: "[]")
        List(values.length()) { index ->
            values.getJSONObject(index).run {
                Entry(
                    summary = LibrarySummary(getString("id"), getString("name"), optString("kind"), optInt("count")),
                    views = optJSONArray("views").let { array ->
                        List(array?.length() ?: 0) { viewIndex ->
                            array!!.getJSONObject(viewIndex).run {
                                JellyfinView(
                                    id = getString("id"),
                                    name = getString("name"),
                                    collectionType = if (isNull("collectionType")) null else getString("collectionType"),
                                    itemCount = optInt("count"),
                                )
                            }
                        }
                    },
                )
            }
        }
            // A connection entry always carries at least one catalog. An id with a third segment is a row written by
            // the one-entry-per-view version, which this screen cannot place; the next refresh replaces it.
            .filter {
                it.summary.id.startsWith(JELLYFIN_LIBRARY_PREFIX) &&
                    it.summary.name.isNotBlank() &&
                    it.views.isNotEmpty() &&
                    jellyfinIsConnectionLibrary(it.summary.id)
            }
    }.getOrDefault(emptyList())

    private companion object {
        const val KEY = "libraries"

        /** One lock across every instance: refresh and sign-out/sign-in each create their own directory over the same preferences. */
        val lock = Any()
    }
}
