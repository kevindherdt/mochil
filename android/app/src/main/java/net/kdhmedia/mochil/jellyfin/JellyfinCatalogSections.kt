package net.kdhmedia.mochil.jellyfin

import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoSection

/**
 * The rows a connection's browse screen draws: Movies then Series in that fixed order, then every mixed catalog
 * under its own name.
 *
 * A `boxsets` catalog is not among them: opening one would list nothing, because a collection is a `BoxSet` folder
 * and this app's grid asks for movies (see [jellyfinSectionKey]). It is counted as unsupported instead.
 *
 * Inside a group the server's order is kept untouched — it is the order AIOStreams exposed its catalogs in, and
 * re-sorting it here would make the same server list differently on two screens. An empty group is not drawn at all.
 */
internal fun jellyfinVideoSections(connectionId: String, views: List<JellyfinView>): List<VideoSection> {
    val drawable = jellyfinDrawableViews(views)
    val groups = listOf(JELLYFIN_SECTION_MOVIES, JELLYFIN_SECTION_SERIES).mapNotNull { title ->
        val catalogs = drawable
            .filter { jellyfinSectionKey(it.collectionType) == JellyfinSectionKey.Group(title) }
            .map { it.catalog(connectionId) }
        catalogs.takeIf { it.isNotEmpty() }?.let { VideoSection(title, it) }
    }
    val ownName = drawable
        .filter { jellyfinSectionKey(it.collectionType) == JellyfinSectionKey.OwnName }
        .map { VideoSection(it.name, listOf(it.catalog(connectionId))) }
    return groups + ownName
}

/** One catalog as a row on its server's screen; opening it browses that catalogue under its own library id. */
internal fun JellyfinView.catalog(connectionId: String): VideoCatalog = VideoCatalog(
    libraryId = jellyfinLibraryId(connectionId, id),
    name = name,
    kind = jellyfinCatalogKind(collectionType),
    count = itemCount,
)
