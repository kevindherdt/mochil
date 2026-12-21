package net.kdhmedia.mochil.jellyfin

import net.kdhmedia.mochil.video.VideoCastMember
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoShow
import net.kdhmedia.mochil.video.VideoSubtitle
import net.kdhmedia.mochil.video.VideoTitleDetails
import org.json.JSONObject

/**
 * Jellyfin's payloads, read into the models the video screens already speak.
 *
 * Every number the app shows comes from the server: the runtime from `RunTimeTicks`, the resume bar from
 * `PlaybackPositionTicks`, the year from `ProductionYear`. Nothing is estimated, so a card cannot claim a runtime the
 * server does not have. Missing fields map to zero and the screens already treat zero as "not known".
 */

private const val TICKS_PER_SECOND = 10_000_000.0
private const val TICKS_PER_MINUTE = 600_000_000.0
private const val BACKDROP_MAX_WIDTH = 960
private const val CAST_PORTRAIT_HEIGHT = 200
private const val MAX_CAST = 12

private fun JSONObject.objects(name: String): List<JSONObject> {
    val array = optJSONArray(name) ?: return emptyList()
    return (0 until array.length()).mapNotNull { array.optJSONObject(it) }
}

private fun JSONObject.strings(name: String): List<String> {
    val array = optJSONArray(name) ?: return emptyList()
    return (0 until array.length()).mapNotNull { array.optString(it).takeIf(String::isNotBlank) }
}

/** The items in a page reply, in the order the server sorted them. */
internal fun jellyfinItems(body: JSONObject): List<JSONObject> = body.objects("Items")

/** The offset of the page after this one, or null when this page ended the list. */
internal fun jellyfinNextOffset(total: Int, start: Int, count: Int): Int? {
    val next = start + count
    return next.takeIf { count > 0 && total > 0 && it < total }
}

internal fun jellyfinItem(json: JSONObject, connection: JellyfinConnection, libraryId: String): VideoItem {
    val base = jellyfinBase(connection.serverUrl)
    val id = json.optString("Id")
    val type = json.optString("Type")
    val name = json.optString("Name")
    val isEpisode = type == "Episode"
    // A `BoxSet` is a folder of titles, not a title: it has no stream to play, and its members are listed in the grid
    // that shows it. Giving it the `/Videos/{id}/stream` URL every other mapped item gets would offer a Play button
    // that answers 404 — the server has no such path for a folder.
    val isFolder = type == "BoxSet"
    val series = json.optString("SeriesName").ifBlank { name }
    val userData = json.optJSONObject("UserData") ?: JSONObject()
    val primaryTag = json.optJSONObject("ImageTags")?.optString("Primary").orEmpty()
    val backdropTag = (json.optJSONArray("BackdropImageTags")?.optString(0) ?: json.optString("ImageTag")).orEmpty()
    return VideoItem(
        id = id,
        libraryId = libraryId,
        title = if (isEpisode) series else name,
        show = if (isEpisode) series else "",
        season = if (isEpisode) json.optInt("ParentIndexNumber", 0) else 0,
        episode = if (isEpisode) json.optInt("IndexNumber", 0) else 0,
        durationSeconds = json.optLong("RunTimeTicks", 0L) / TICKS_PER_SECOND,
        artworkPath = if (id.isBlank()) "" else jellyfinImageUrl(base, id, primaryTag, JELLYFIN_CARD_ART_HEIGHT),
        streamPath = if (isFolder) "" else jellyfinStreamUrl(base, id),
        hlsPath = "",
        resumeSeconds = userData.optLong("PlaybackPositionTicks", 0L) / TICKS_PER_SECOND,
        subtitles = if (isFolder) emptyList() else jellyfinSubtitles(json, base, id),
        finished = userData.optBoolean("Played", false),
        episodeTitle = if (isEpisode) name else "",
        revision = json.optString("Etag"),
        year = json.optInt("ProductionYear", 0),
        overview = json.optString("Overview"),
        backdropPath = if (id.isBlank()) "" else jellyfinBackdropUrl(base, id, backdropTag, BACKDROP_MAX_WIDTH),
        videoHeight = jellyfinVideoHeight(json),
        // A static stream is the file as it is: the card may say "Direct Play" without a guess. A folder has no file.
        directPlay = !isFolder,
        folder = isFolder,
    )
}

/**
 * The text subtitle tracks of an item, already pointing at the server.
 *
 * Image-based tracks (PGS, VOBSUB) are left out on purpose: they cannot be handed to the player as text, and a
 * transcode burns them into the picture, so the user sees them without choosing anything. Listing them would offer a
 * track that fails to appear.
 */
internal fun jellyfinSubtitles(json: JSONObject, base: String, itemId: String): List<VideoSubtitle> {
    val sources = json.objects("MediaSources")
    val source = sources.firstOrNull() ?: return emptyList()
    val sourceId = source.optString("Id").ifBlank { itemId }
    return source.objects("MediaStreams").mapNotNull { stream ->
        if (stream.optString("Type") != "Subtitle") return@mapNotNull null
        if (!stream.optBoolean("IsTextSubtitleStream", true)) return@mapNotNull null
        val index = stream.optInt("Index", -1).takeIf { it >= 0 } ?: return@mapNotNull null
        VideoSubtitle(
            index = index,
            language = stream.optString("Language"),
            title = stream.optString("DisplayTitle").ifBlank { stream.optString("Title") },
            default = stream.optBoolean("IsDefault", false),
            url = jellyfinSubtitleUrl(base, itemId, sourceId, index),
        )
    }
}

/** The tallest video stream the server probed, which is what the player's aspect ratio is decided on. */
internal fun jellyfinVideoHeight(json: JSONObject): Int? {
    val sources = json.objects("MediaSources")
    for (source in sources) {
        for (stream in source.objects("MediaStreams")) {
            if (stream.optString("Type") == "Video" && stream.optInt("Height", 0) > 0) return stream.optInt("Height")
        }
    }
    return null
}

internal fun jellyfinShow(json: JSONObject, connection: JellyfinConnection, libraryId: String): VideoShow {
    val base = jellyfinBase(connection.serverUrl)
    val id = json.optString("Id")
    val count = json.optInt("RecursiveItemCount", json.optInt("ChildCount", 0))
    val unplayed = json.optInt("RecursiveUnplayedItemCount", -1)
    val primaryTag = json.optJSONObject("ImageTags")?.optString("Primary").orEmpty()
    return VideoShow(
        name = json.optString("Name"),
        // Jellyfin has no separate source name; the series id is what the details call is made with.
        sourceName = id,
        itemId = id,
        count = count,
        // Seasons are read from the server when a show is opened, never guessed from a count.
        seasons = emptyList(),
        artworkPath = if (id.isBlank()) "" else jellyfinImageUrl(base, id, primaryTag, JELLYFIN_CARD_ART_HEIGHT),
        watchedCount = if (unplayed in 0..count) count - unplayed else 0,
        inProgressCount = 0,
        year = json.optInt("ProductionYear", 0),
        overview = json.optString("Overview"),
    )
}

internal fun jellyfinDetails(json: JSONObject, connection: JellyfinConnection): VideoTitleDetails {
    val base = jellyfinBase(connection.serverUrl)
    return VideoTitleDetails(
        genres = json.strings("Genres"),
        runtimeMinutes = (json.optLong("RunTimeTicks", 0L) / TICKS_PER_MINUTE).toInt(),
        rating = json.optDouble("CommunityRating", 0.0),
        certification = json.optString("OfficialRating"),
        cast = json.objects("People")
            .filter { it.optString("Type") == "Actor" }
            .take(MAX_CAST)
            .map { person ->
                val portrait = person.optString("PrimaryImageTag")
                VideoCastMember(
                    name = person.optString("Name"),
                    character = person.optString("Role"),
                    portraitPath = if (portrait.isBlank()) "" else
                        jellyfinImageUrl(base, person.optString("Id"), portrait, CAST_PORTRAIT_HEIGHT),
                )
            },
    )
}
