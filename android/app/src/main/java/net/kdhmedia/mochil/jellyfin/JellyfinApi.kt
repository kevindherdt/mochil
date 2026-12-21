package net.kdhmedia.mochil.jellyfin

import java.net.URLEncoder

/**
 * The URLs a Jellyfin library is read through.
 *
 * Kept apart from the client so the exact path and query of each request can be asserted without a server: the wrong
 * `Recursive`, a missing `ParentId` or a typo in a field name is invisible until a grid comes back empty.
 *
 * Nothing here puts the access token in a URL. Jellyfin accepts `api_key` as a query parameter; this app never uses it,
 * because URLs end up in logs, redirects and screenshots (`docs/ANDROID_STANDALONE_SOURCES.md`).
 */

/** One page of a grid. Jellyfin's default is unlimited, which a phone should never ask for. */
internal const val JELLYFIN_PAGE_SIZE = 60

/** The "continue watching" rail is a strip, not a page. */
internal const val JELLYFIN_CONTINUE_LIMIT = 12

/** The tallest card artwork this app draws, so the server scales instead of the phone. */
internal const val JELLYFIN_CARD_ART_HEIGHT = 440

/**
 * What a catalog grid asks for, in one request for every catalog.
 *
 * `BoxSet` is in the list because a `boxsets` view holds collections and `/Items` drops every entry whose type was not
 * requested, so asking a collection view for films alone answers with an empty page and a zero total (`pageFilter` in
 * the server's `/Items` handler). The extra type costs a film library nothing: items are scoped by `ParentId`, so no
 * collection can appear under a films view.
 */
internal const val JELLYFIN_ITEM_TYPES = "Movie,BoxSet"

private const val ITEM_FIELDS =
    "Overview,ProductionYear,RunTimeTicks,ChildCount,RecursiveItemCount,RecursiveUnplayedItemCount,UserData," +
        "SeriesInfo,ParentIndexNumber,IndexNumber,MediaSources,ImageTags,BackdropImageTags"

internal fun jellyfinItemsUrl(
    base: String,
    userId: String,
    viewId: String,
    types: String,
    query: String,
    startIndex: Int,
    limit: Int = JELLYFIN_PAGE_SIZE,
): String = listOfNotNull(
    "${jellyfinBase(base)}/Users/${jellyfinQueryValue(userId)}/Items",
    "ParentId=${jellyfinQueryValue(viewId)}",
    "IncludeItemTypes=${jellyfinQueryValue(types)}",
    "Recursive=true",
    "SortBy=SortName",
    "SortOrder=Ascending",
    "Fields=${jellyfinQueryValue(ITEM_FIELDS)}",
    "ImageTypeLimit=1",
    "EnableImageTypes=Primary",
    "Limit=$limit",
    "StartIndex=$startIndex",
    query.trim().takeIf { it.isNotEmpty() }?.let { "searchTerm=${jellyfinQueryValue(it)}" },
).let { parts -> parts.first() + "?" + parts.drop(1).joinToString("&") }

/**
 * Episodes of one series, or of one season of it.
 *
 * `season` is Jellyfin's season *number* (`ParentIndexNumber`), not a season item id: the show page carries numbers.
 */
internal fun jellyfinEpisodesUrl(
    base: String,
    userId: String,
    seriesId: String,
    season: Int?,
    startIndex: Int,
    limit: Int = JELLYFIN_PAGE_SIZE,
): String = listOfNotNull(
    "${jellyfinBase(base)}/Shows/${jellyfinQueryValue(seriesId)}/Episodes",
    "userId=${jellyfinQueryValue(userId)}",
    "Fields=${jellyfinQueryValue(ITEM_FIELDS)}",
    "ImageTypeLimit=1",
    "EnableImageTypes=Primary",
    "SortBy=ParentIndexNumber,IndexNumber",
    "Limit=$limit",
    "StartIndex=$startIndex",
    season?.let { "season=$it" },
).let { parts -> parts.first() + "?" + parts.drop(1).joinToString("&") }

/** What the library's owner is part-way through, already narrowed to this view. */
internal fun jellyfinResumeUrl(base: String, userId: String, viewId: String): String =
    "${jellyfinBase(base)}/Users/${jellyfinQueryValue(userId)}/Items/Resume?" + listOf(
        "ParentId=${jellyfinQueryValue(viewId)}",
        "MediaTypes=Video",
        "Fields=${jellyfinQueryValue(ITEM_FIELDS)}",
        "ImageTypeLimit=1",
        "EnableImageTypes=Primary",
        "Limit=$JELLYFIN_CONTINUE_LIMIT",
    ).joinToString("&")

internal fun jellyfinDetailsUrl(base: String, userId: String, itemId: String): String =
    "${jellyfinBase(base)}/Users/${jellyfinQueryValue(userId)}/Items/${jellyfinQueryValue(itemId)}"

/**
 * A card-sized image: the server scales once, and the phone never downloads a poster at full resolution.
 *
 * `tag` is a cache-buster the server hands out with a listing, never the identity of the image: `/Items/{id}/Images/
 * Primary` answers for any item that has a primary image, tagged or not. A listing that omits `ImageTags` (a catalog
 * row assembled from metadata the server only knows by id) therefore still has a poster; asking for one only when a
 * tag was present is what left those cards empty.
 */
internal fun jellyfinImageUrl(base: String, itemId: String, tag: String?, maxHeight: Int): String =
    "${jellyfinBase(base)}/Items/${jellyfinQueryValue(itemId)}/Images/Primary?" + listOfNotNull(
        tag?.takeIf { it.isNotBlank() }?.let { "tag=${jellyfinQueryValue(it)}" },
        "maxHeight=$maxHeight",
        "quality=90",
    ).joinToString("&")

/**
 * The two-to-one picture behind a detail page, with the same rule as the poster: [tag] busts a cache the server
 * handed out with a listing, it does not decide whether the image exists. A title whose `BackdropImageTags` the
 * listing left out still has its backdrop, so the path is built from the id.
 */
internal fun jellyfinBackdropUrl(base: String, itemId: String, tag: String?, maxWidth: Int): String =
    "${jellyfinBase(base)}/Items/${jellyfinQueryValue(itemId)}/Images/Backdrop/0?" + listOfNotNull(
        tag?.takeIf { it.isNotBlank() }?.let { "tag=${jellyfinQueryValue(it)}" },
        "maxWidth=$maxWidth",
    ).joinToString("&")

/**
 * The original file of one media source, streamed as-is: no transcoding on a LAN, which is what a phone wants from a
 * home server.
 *
 * `static=true` asks for the file itself; [mediaSourceId] and [playSessionId] name the version and the play the server
 * already agreed to, both taken from its `PlaybackInfo` reply. An empty either leaves the server to pick, which is what
 * a title the app has not played yet is.
 */
internal fun jellyfinStreamUrl(
    base: String,
    itemId: String,
    mediaSourceId: String = "",
    playSessionId: String = "",
): String = "${jellyfinBase(base)}/Videos/${jellyfinQueryValue(itemId)}/stream?" + listOfNotNull(
    "static=true",
    mediaSourceId.takeIf { it.isNotBlank() }?.let { "mediaSourceId=${jellyfinQueryValue(it)}" },
    playSessionId.takeIf { it.isNotBlank() }?.let { "PlaySessionId=${jellyfinQueryValue(it)}" },
).joinToString("&")

/**
 * The question that must be asked before a title can play: which versions exist, under which play session, and with
 * which request headers each one may be fetched.
 *
 * The access token stays in the request header, never in this URL (`docs/ANDROID_STANDALONE_SOURCES.md`).
 */
internal fun jellyfinPlaybackInfoUrl(base: String, itemId: String, mediaSourceId: String = ""): String =
    "${jellyfinBase(base)}/Items/${jellyfinQueryValue(itemId)}/PlaybackInfo" +
        (mediaSourceId.takeIf { it.isNotBlank() }?.let { "?MediaSourceId=${jellyfinQueryValue(it)}" } ?: "")

/** One subtitle track as WebVTT, converted by the server: the player only reads text it can render. */
internal fun jellyfinSubtitleUrl(
    base: String,
    itemId: String,
    mediaSourceId: String,
    index: Int,
    format: String = "vtt",
): String = "${jellyfinBase(base)}/Videos/${jellyfinQueryValue(itemId)}/${jellyfinQueryValue(mediaSourceId)}" +
    "/Subtitles/$index/Stream.$format"

/**
 * A playback report: start, move, stop.
 *
 * Jellyfin's own clients post these so the server can keep the item's resume position and its watched state current.
 * The position is the only thing that moves; the identity of the player never does.
 */
internal fun jellyfinSessionUrl(base: String, action: String): String = when (action) {
    "Playing" -> "${jellyfinBase(base)}/Sessions/Playing"
    else -> "${jellyfinBase(base)}/Sessions/Playing/$action"
}

/** Marking an item watched, or unmarking it: `POST` played it, `DELETE` puts it back. */
internal fun jellyfinPlayedUrl(base: String, userId: String, itemId: String): String =
    "${jellyfinBase(base)}/Users/${jellyfinQueryValue(userId)}/PlayedItems/${jellyfinQueryValue(itemId)}"

/** Taking a title off the server's own resume row without claiming it was watched. */
internal fun jellyfinHideFromResumeUrl(base: String, userId: String, itemId: String): String =
    "${jellyfinBase(base)}/Users/${jellyfinQueryValue(userId)}/Items/${jellyfinQueryValue(itemId)}/HideFromResume?hide=true"

/** The headers every authenticated Jellyfin request carries: the token here and nowhere else. */
internal fun jellyfinAuthHeaders(deviceId: String, token: String): Map<String, String> = mapOf(
    "X-Emby-Authorization" to jellyfinAuthorizationHeader(deviceId, jellyfinClientVersion(), token),
    "Accept" to "application/json",
)

/** The view id out of a library id this app minted, or null when the id is not a whole Jellyfin library id. */
internal fun jellyfinViewId(libraryId: String): String? {
    if (!libraryId.startsWith(JELLYFIN_LIBRARY_PREFIX)) return null
    val rest = libraryId.substring(JELLYFIN_LIBRARY_PREFIX.length)
    val separator = rest.indexOf(':')
    if (separator <= 0 || separator == rest.length - 1) return null
    return rest.substring(separator + 1)
}

internal fun jellyfinBase(raw: String): String = normalizedJellyfinServerUrl(raw)

/** `URLEncoder.encode(String, Charset)` is API 33; the String overload is the one every API level has. */
@Suppress("DEPRECATION")
private fun jellyfinQueryValue(value: String): String =
    URLEncoder.encode(value, "UTF-8").replace("+", "%20")
