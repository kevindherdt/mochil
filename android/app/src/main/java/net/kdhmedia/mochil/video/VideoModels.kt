package net.kdhmedia.mochil.video

import net.kdhmedia.mochil.video.source.VideoPlaybackVersion

/**
 * One subtitle track.
 *
 * [url] is absolute when the source serves subtitles itself (Jellyfin does); blank means the track is fetched through
 * the Mochil server's own subtitle path, which is what a Mochil library always has.
 */
data class VideoSubtitle(
    val index: Int,
    val language: String,
    val title: String,
    val default: Boolean,
    val url: String = "",
)

data class VideoItem(
    val id: String,
    val libraryId: String,
    val title: String,
    val show: String,
    val season: Int,
    val episode: Int,
    val durationSeconds: Double,
    val artworkPath: String,
    val streamPath: String,
    val hlsPath: String,
    val resumeSeconds: Double,
    val subtitles: List<VideoSubtitle>,
    val dismissed: Boolean = false,
    val finished: Boolean = false,
    val progressRevision: Long = 0,
    val episodeTitle: String = "",
    val revision: String = "",
    val year: Int = 0,
    val overview: String = "",
    val backdropPath: String = "",
    /** The tallest video stream's height, from the server's probe; null when it recorded none. */
    val videoHeight: Int? = null,
    /** The file plays as it is, so the card can say so instead of offering a guess. */
    val directPlay: Boolean = false,
    /**
     * A folder of titles rather than one: a Jellyfin `BoxSet`, whose members are listed in this same grid.
     *
     * A folder has no stream — the server has no `/Videos/{id}/stream` for one — so it is never played and never
     * offers Play; opening it lists what is inside instead.
     */
    val folder: Boolean = false,
) {
    val displayTitle: String get() = episodeTitle.ifBlank { title }
    val playable: Boolean get() = !folder && (streamPath.isNotBlank() || hlsPath.isNotBlank())
    val progressFraction: Float get() = if (durationSeconds > 0) (resumeSeconds / durationSeconds).toFloat().coerceIn(0f, 1f) else 0f
}

data class VideoShow(
    val name: String,
    val sourceName: String,
    val itemId: String,
    val count: Int,
    val seasons: List<Int>,
    val artworkPath: String,
    val watchedCount: Int = 0,
    val inProgressCount: Int = 0,
    val year: Int = 0,
    val overview: String = "",
    val backdropPath: String = "",
) {
    val watchFraction: Float get() = if (count > 0) (watchedCount.toFloat() / count).coerceIn(0f, 1f) else 0f
    val completed: Boolean get() = count > 0 && watchedCount >= count
    val watchLabel: String get() = when {
        completed -> "Played"
        watchedCount > 0 -> "$watchedCount of $count played"
        inProgressCount > 0 -> "In progress"
        else -> "$count episodes"
    }
}

/** What TMDB adds about a whole show or movie: genres, minutes per episode or film, age rating and score. */
data class VideoCastMember(val name: String, val character: String = "", val portraitPath: String = "")
data class VideoTitleDetails(val genres: List<String> = emptyList(), val runtimeMinutes: Int = 0, val rating: Double = 0.0, val certification: String = "", val cast: List<VideoCastMember> = emptyList())

data class VideoState(
    val libraryId: String = "",
    val libraryKind: String = "",
    val items: List<VideoItem> = emptyList(),
    val shows: List<VideoShow> = emptyList(),
    val selectedShow: VideoShow? = null,
    val selectedSeason: Int? = null,
    /**
     * The collection this grid is a member list of, or null on an ordinary grid.
     *
     * Opening a folder ([VideoItem.folder]) lists its members in this same grid under the folder's own id, which is
     * what `ParentId` becomes. This field is the catalog the folder was opened from, so Back returns there with the
     * name it had rather than guessing one from an id.
     */
    val collection: VideoCollectionEntry? = null,
    val continueWatching: List<VideoItem> = emptyList(),
    val query: String = "",
    val searchOpen: Boolean = false,
    val layout: VideoLayout = VideoLayout.Covers,
    val loading: Boolean = false,
    val showLoadingMore: Boolean = false,
    val showNextOffset: Int? = null,
    val showPagingError: String? = null,
    val itemLoadingMore: Boolean = false,
    val itemNextOffset: Int? = null,
    val itemPagingError: String? = null,
    val error: String? = null,
    val details: Map<String, VideoTitleDetails> = emptyMap(),
    val versionChoice: VideoVersionChoice? = null,
    val versionsAvailable: Boolean = false,
) {
    private val showingShows: Boolean get() = selectedShow == null && libraryKind in setOf("tv", "anime")
    val loadingMore: Boolean get() = if (showingShows) showLoadingMore else itemLoadingMore
    val nextOffset: Int? get() = if (showingShows) showNextOffset else itemNextOffset
    val pagingError: String? get() = if (showingShows) showPagingError else itemPagingError
}

/** One catalog inside a server's rail entry; opening it browses that catalogue under its own library id. */
data class VideoCatalog(
    val libraryId: String,
    val name: String,
    val kind: String,
    val count: Int = 0,
)

/**
 * A collection whose members a grid is listing, and the catalog the folder was opened from.
 *
 * [id] is the folder's own item id and what the member request sends as `ParentId`; [name] is the folder's title; the
 * catalog fields are where Back goes.
 */
data class VideoCollectionEntry(
    val id: String,
    val name: String,
    val catalogId: String,
    val catalogKind: String,
)

/** A named group of catalogs on a server's browse screen, drawn in the order the list arrives in. */
data class VideoSection(val title: String, val catalogs: List<VideoCatalog>)

/** What Home asks the catalogue for: which video libraries to fill, in rail order. */
data class VideoShelfRequest(val libraryId: String, val title: String)

/**
 * The open version chooser: the title it was opened for, the rows the server listed, and which of them is preselected.
 *
 * It lives in [VideoState] rather than beside it because the details page and the player's overlay open the same list,
 * and both read it back out of the same state. [selected] is the remembered id while the server still lists it; empty
 * means the server's own first row, which is its ranking.
 */
data class VideoVersionChoice(
    val item: VideoItem,
    val versions: List<VideoPlaybackVersion> = emptyList(),
    val loading: Boolean = false,
    val error: String = "",
    val selected: String = "",
) {
    /** The rows a person may pick: everything the server sent that is an actual copy, in the server's order. */
    val choices: List<VideoPlaybackVersion> get() = versions.filter { it.playable }
}

/** One library's newest titles, drawn as a row under Continue watching on the TV home. */
data class VideoShelf(val libraryId: String, val title: String, val items: List<VideoItem>)

/**
 * One row on a server's browse screen: the catalog it came from and the posters its first page held.
 *
 * A film catalog fills [items] and a series catalog fills [shows]; one row is never both. This is not a [VideoShelf]
 * because that one is Home's newest-titles row and can only carry films, while a browse row has to draw whichever
 * kind its catalog holds.
 */
data class VideoBrowseShelf(
    val catalog: VideoCatalog,
    val items: List<VideoItem> = emptyList(),
    val shows: List<VideoShow> = emptyList(),
)

/**
 * How many titles a home row shows. Sixteen fills the widest TV row this app draws twice over, so the row scrolls
 * sideways like a streaming service instead of ending two-thirds across the screen.
 */
internal const val TV_SHELF_LIMIT = 16

/**
 * A title's subtitle tracks, one line each: `index`, language, title, whether it is the default, and its URL, split by
 * tabs.
 *
 * One line per track because the player splits on newlines, and tabs because a title carries spaces while the URL
 * carries both.
 */
internal fun VideoItem.encodedVideoSubtitles(): String = subtitles.joinToString("\n") {
    "${it.index}\t${it.language.videoSubtitleField()}\t${it.title.videoSubtitleField()}\t${it.default}\t" +
        it.url.videoSubtitleField()
}

private fun String.videoSubtitleField(): String = replace(Regex("[\\t\\r\\n]"), " ")
