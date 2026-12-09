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

/** `jellyfin:{connectionId}:{viewId}` — the shape [net.kdhmedia.mochil.video.source.videoSourceKeyFor] parses back. */
internal fun jellyfinLibraryId(connectionId: String, viewId: String): String =
    "$JELLYFIN_LIBRARY_PREFIX$connectionId:$viewId"

/**
 * A Jellyfin view's `CollectionType` in the app's library vocabulary, or null when the app has no screen for it.
 *
 * Music, books and photo libraries are dropped on purpose: they would appear in the rail as a library that opens an
 * empty video grid, which reads as a broken server rather than an unbuilt feature.
 */
internal fun jellyfinLibraryKind(collectionType: String?): String? = when (collectionType?.lowercase()) {
    "movies" -> "movies"
    "tvshows" -> "tv"
    else -> null
}

/**
 * The rail entries one connection contributes, in the order the server listed them.
 *
 * A view without an id or a name, or with a type the app cannot show, is not an entry: the count of what was dropped is
 * returned so a settings screen can say "3 libraries skipped" rather than staying silent.
 */
/** How many of a server's views the app has no screen for, so the settings row can say so once. */
internal fun jellyfinDroppedLibraries(views: List<JellyfinView>): Int =
    views.count { view -> jellyfinLibraryKind(view.collectionType) == null }

internal fun jellyfinLibraries(connection: JellyfinConnection, views: List<JellyfinView>): List<LibrarySummary> =
    views.mapNotNull { view ->
        val kind = jellyfinLibraryKind(view.collectionType) ?: return@mapNotNull null
        if (view.id.isBlank() || view.name.isBlank()) return@mapNotNull null
        LibrarySummary(
            id = jellyfinLibraryId(connection.id, view.id),
            name = view.name,
            kind = kind,
            count = view.itemCount,
        )
    }

/**
 * The Jellyfin libraries the rail shows, kept on the device so a phone that boots without a network still lists the
 * last known servers instead of an empty shelf.
 *
 * Kept apart from the server's own library directory on purpose: signing out of a Jellyfin server must remove exactly
 * that server's entries, and nothing else can then overwrite them.
 */
internal class JellyfinLibraryDirectory(context: Context) {
    private val preferences = context.getSharedPreferences("jellyfin_libraries", Context.MODE_PRIVATE)

    fun libraries(): List<LibrarySummary> = decode(preferences.getString(KEY, null))

    /** Replaces the entries for one connection and leaves every other server untouched. */
    fun save(connectionId: String, libraries: List<LibrarySummary>) {
        val others = libraries().filterNot { it.id.startsWith("$JELLYFIN_LIBRARY_PREFIX$connectionId:") }
        preferences.edit().putString(KEY, encode(others + libraries)).apply()
    }

    fun remove(connectionId: String) {
        val remaining = libraries().filterNot { it.id.startsWith("$JELLYFIN_LIBRARY_PREFIX$connectionId:") }
        preferences.edit().putString(KEY, encode(remaining)).remove(droppedKey(connectionId)).apply()
    }

    /** Libraries this server has that the app cannot show yet, from the last good refresh. */
    fun dropped(connectionId: String): Int = preferences.getInt(droppedKey(connectionId), 0)

    fun saveDropped(connectionId: String, dropped: Int) {
        preferences.edit().putInt(droppedKey(connectionId), dropped).apply()
    }

    private fun droppedKey(connectionId: String) = "dropped:$connectionId"

    private fun encode(libraries: List<LibrarySummary>): String = JSONArray().apply {
        libraries.forEach { library ->
            put(
                JSONObject()
                    .put("id", library.id)
                    .put("name", library.name)
                    .put("kind", library.kind)
                    .put("count", library.count),
            )
        }
    }.toString()

    private fun decode(raw: String?): List<LibrarySummary> = runCatching {
        val values = JSONArray(raw ?: "[]")
        List(values.length()) { index ->
            values.getJSONObject(index).run {
                LibrarySummary(getString("id"), getString("name"), optString("kind"), optInt("count"))
            }
        }.filter { it.id.startsWith(JELLYFIN_LIBRARY_PREFIX) && it.name.isNotBlank() }
    }.getOrDefault(emptyList())

    private companion object {
        const val KEY = "libraries"
    }
}
