package net.kdhmedia.mochil.catalogue

/**
 * The rail entry that stands for a whole server-side Jellyfin connection.
 *
 * Server libraries are `jellyfin-srv:<connectionId>:<viewId>`; the connected app collapses them into one
 * rail entry per connection, deliberately separate from the on-device `jellyfin:` prefix's connection entry.
 */
internal const val CONNECTED_CONNECTION_LIBRARY_PREFIX = "jellyfin-srv-connection:"
internal const val JELLYFIN_CONNECTION_FALLBACK_NAME = "Jellyfin"

internal fun connectedConnectionLibraryId(connectionId: String): String =
    CONNECTED_CONNECTION_LIBRARY_PREFIX + connectionId

internal fun isConnectedConnectionLibraryId(libraryId: String): Boolean =
    libraryId.startsWith(CONNECTED_CONNECTION_LIBRARY_PREFIX) &&
        libraryId.length > CONNECTED_CONNECTION_LIBRARY_PREFIX.length

/** The server-side connection id inside a [connectedConnectionLibraryId], or null for any other id. */
internal fun connectedConnectionIdOf(libraryId: String): String? =
    if (isConnectedConnectionLibraryId(libraryId)) libraryId.removePrefix(CONNECTED_CONNECTION_LIBRARY_PREFIX) else null

/**
 * Collapse server-side Jellyfin libraries carrying the same `jellyfin_connection_id` into one rail entry per
 * connection, labelled with the connection name (falling back to "Jellyfin"). The entry sits where the first
 * view appeared and keeps the views in server order; plain libraries and the device-direct `jellyfin:` rows are
 * returned untouched in their original order.
 */
internal fun groupConnectedLibraries(libraries: List<LibrarySummary>): List<LibrarySummary> {
    val grouped = mutableListOf<LibrarySummary>()
    val connectionIndex = mutableMapOf<String, Int>()
    for (library in libraries) {
        if (isConnectedConnectionLibraryId(library.id)) {
            grouped += library
            continue
        }
        val connectionId = library.jellyfinConnectionId?.trim()?.takeIf(String::isNotEmpty)
        if (connectionId == null) {
            grouped += library
            continue
        }
        val index = connectionIndex[connectionId]
        if (index == null) {
            connectionIndex[connectionId] = grouped.size
            grouped += LibrarySummary(
                id = connectedConnectionLibraryId(connectionId),
                name = library.jellyfinConnectionName?.trim()?.takeIf(String::isNotEmpty) ?: JELLYFIN_CONNECTION_FALLBACK_NAME,
                kind = library.kind,
                count = library.count,
                jellyfinConnectionId = connectionId,
                jellyfinConnectionName = library.jellyfinConnectionName?.trim()?.takeIf(String::isNotEmpty),
            )
        } else {
            val existing = grouped[index]
            val name = if (existing.name == JELLYFIN_CONNECTION_FALLBACK_NAME) {
                library.jellyfinConnectionName?.trim()?.takeIf(String::isNotEmpty) ?: existing.name
            } else {
                existing.name
            }
            grouped[index] = existing.copy(name = name, count = existing.count + library.count)
        }
    }
    return grouped
}

/** One section of a connected Jellyfin connection's hub screen. */
internal data class ConnectionHubSection(
    val id: String,
    val title: String,
    val libraries: List<LibrarySummary>,
)

private val CONNECTED_FAVORITE_VIEW_IDS = setOf("favorites-movies", "favorites-shows")

internal fun LibrarySummary.isConnectedFavoriteLibrary(): Boolean =
    jellyfinFavorite == true || id.substringAfterLast(':').let { it in CONNECTED_FAVORITE_VIEW_IDS }

/**
 * The connected hub's sections in fixed order: Favorites, Movies, Shows, Files. Inferred views count only as
 * Files and favorite virtual libraries only as Favorites; empty sections are omitted.
 */
internal fun connectionHubSections(libraries: List<LibrarySummary>): List<ConnectionHubSection> {
    val favorites = libraries.filter { it.isConnectedFavoriteLibrary() }
    val regular = libraries.filterNot { it.isConnectedFavoriteLibrary() }
    val inferred = regular.filter { it.jellyfinInferredKind == true }
    val typed = regular.filter { it.jellyfinInferredKind != true }
    return listOf(
        ConnectionHubSection("favorites", "Favorites", favorites),
        ConnectionHubSection("movies", "Movies", typed.filter { it.kind.equals("movies", ignoreCase = true) }),
        ConnectionHubSection("shows", "Shows", typed.filter { it.kind.equals("tv", ignoreCase = true) }),
        ConnectionHubSection("files", "Files", inferred),
    ).filter { it.libraries.isNotEmpty() }
}

/** The raw server libraries belonging to one connection, in server order. */
internal fun LibraryState.connectedHubLibraries(connectionId: String): List<LibrarySummary> {
    val source = visibleSourceLibraries.ifEmpty { allLibraries }
    return source.filter { library ->
        !isConnectedConnectionLibraryId(library.id) && library.jellyfinConnectionId?.trim() == connectionId
    }
}
