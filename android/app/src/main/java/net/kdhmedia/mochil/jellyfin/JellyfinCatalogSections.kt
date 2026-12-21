package net.kdhmedia.mochil.jellyfin

import net.kdhmedia.mochil.video.VideoCatalog
import net.kdhmedia.mochil.video.VideoSection

/**
 * The rows a connection's browse screen draws: Movies, Series then Collections in that fixed order, then every mixed
 * catalog under its own name.
 *
 * A Collections catalog lists `BoxSet` folders, which the grid shows as tappable covers rather than playable films:
 * opening one lists its members in the same grid (`ParentId=<boxset id>`). See [jellyfinSectionKey].
 *
 * Inside a group the server's order is kept untouched — it is the order the server exposed its catalogs in, and
 * re-sorting it here would make the same server list differently on two screens. An empty group is not drawn at all.
 */
internal fun jellyfinVideoSections(connectionId: String, views: List<JellyfinView>): List<VideoSection> {
    val drawable = jellyfinDrawableViews(views)
    val groups = listOf(JELLYFIN_SECTION_MOVIES, JELLYFIN_SECTION_SERIES, JELLYFIN_SECTION_COLLECTIONS)
        .mapNotNull { title ->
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

/**
 * The catalogs a connection's browse screen shows under one tab: `Series` is that group, `Movies` is everything else —
 * the film group, the Collections group and every mixed catalog, since a catalog the server did not type holds films.
 *
 * The server's order is kept. This is the same grouping [jellyfinVideoSections] already sorted the views into, read
 * back as one flat list so the screen can draw a row per catalog instead of a heading per group.
 */
internal fun jellyfinBrowseCatalogs(sections: List<VideoSection>, series: Boolean): List<VideoCatalog> =
    sections.filter { (it.title == JELLYFIN_SECTION_SERIES) == series }.flatMap { it.catalogs }

/** Whether a connection has anything to put under this tab; a tab with no catalogs is not drawn at all. */
internal fun jellyfinBrowseHasTab(sections: List<VideoSection>, series: Boolean): Boolean =
    jellyfinBrowseCatalogs(sections, series).isNotEmpty()

/**
 * Whether a catalog is a way of narrowing the library rather than a collection of titles to look at.
 *
 * Servers publish `By Year` and `Language` next to `Popular` and `Netflix`; as shelves they read as a form
 * ("Language" opening a list of languages), so the browse screen keeps them behind one Filters control instead.
 * The server gives no type for them, so the name is all there is to go by.
 */
internal fun jellyfinIsFilterCatalog(catalog: VideoCatalog): Boolean =
    catalog.name.trim().lowercase() in JELLYFIN_FILTER_CATALOG_NAMES

private val JELLYFIN_FILTER_CATALOG_NAMES = setOf("by year", "year", "language", "by language")
