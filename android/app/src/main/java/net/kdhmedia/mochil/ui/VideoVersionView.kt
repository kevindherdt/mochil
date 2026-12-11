package net.kdhmedia.mochil.ui

import android.content.Context
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import java.util.Locale

/** The picture size a copy falls in. [Other] is anything under 600 lines, or a copy that does not say. */
internal enum class VersionTier(val label: String) {
    Uhd("4K"), FullHd("1080p"), Hd("720p"), Other("Other"),
}

/** How the rows are ordered. [Best] keeps the server's own ranking and only lifts copies that start at once. */
internal enum class VersionOrder(val label: String) {
    Best("Best"), Resolution("Resolution"), Size("Size"),
}

/**
 * What a person asked the chooser to show: one picture size or all of them ([tier] null), the order, and whether
 * copies the service does not hold yet are left out ([cachedOnly]).
 */
internal data class VersionView(
    val tier: VersionTier? = null,
    val order: VersionOrder = VersionOrder.Best,
    val cachedOnly: Boolean = true,
    val perTier: Int = PerTier,
) {
    companion object {
        /** A television has no controls for these, so it keeps every copy, uncapped, and only ranks them. */
        val Television = VersionView(cachedOnly = false, perTier = Int.MAX_VALUE)

        /** With no tier chosen each picture size lists at most this many, so a title with hundreds stays scannable. */
        const val PerTier = 25
    }
}

/**
 * The rows the chooser draws and what was left out of them, so the heading can say "12 of 140" instead of silently
 * dropping the rest.
 */
internal data class ArrangedVersions(
    val rows: List<VideoPlaybackVersion>,
    val total: Int,
    val hiddenUncached: Int,
) {
    val shown: Int get() = rows.count { it.playable }
}

/** The vertical resolution a copy advertises: the label the server drew first, else the stream's measured height. */
internal fun versionLines(version: VideoPlaybackVersion): Int {
    val label = versionFacts(version).resolution.lowercase(Locale.ROOT)
    return when {
        label == "8k" -> 4320
        label == "4k" -> 2160
        label.endsWith("p") -> label.dropLast(1).toIntOrNull() ?: version.height
        else -> version.height
    }
}

internal fun versionTier(version: VideoPlaybackVersion): VersionTier {
    val lines = versionLines(version)
    return when {
        lines >= 2000 -> VersionTier.Uhd
        lines >= 1000 -> VersionTier.FullHd
        lines >= 600 -> VersionTier.Hd
        else -> VersionTier.Other
    }
}

/** 0 for a copy known to start at once, 1 when the source cannot say, 2 for one that has to be fetched first. */
private fun cachedRank(version: VideoPlaybackVersion) = when (version.cached) {
    true -> 0
    null -> 1
    false -> 2
}

/**
 * Filters, orders and caps [versions] for [view]. Pure, and stable: copies the key does not separate keep the server's
 * order, which is the person's formatter ranking.
 *
 * Hiding uncached copies only drops those the source says are uncached; when that would leave nothing, they are all
 * shown rather than an empty list for a title that does have copies. Rows that are not copies (a notice sentence) go
 * last and are never filtered, so "nothing found" still explains itself.
 */
internal fun arrangeVersions(versions: List<VideoPlaybackVersion>, view: VersionView): ArrangedVersions {
    val notices = versions.filterNot { it.playable }
    val copies = versions.filter { it.playable }
    val kept = copies.filter { view.tier == null || versionTier(it) == view.tier }
    val ready = kept.filter { it.cached != false }
    val pool = if (view.cachedOnly && ready.isNotEmpty()) ready else kept
    val ordered = when (view.order) {
        VersionOrder.Best -> pool.sortedBy(::cachedRank)
        VersionOrder.Resolution -> pool.sortedWith(
            compareByDescending<VideoPlaybackVersion> { versionLines(it) }.thenBy(::cachedRank).thenByDescending { it.sizeBytes },
        )
        VersionOrder.Size -> pool.sortedWith(compareByDescending<VideoPlaybackVersion> { it.sizeBytes }.thenBy(::cachedRank))
    }
    val capped = if (view.tier != null) ordered else {
        val seen = mutableMapOf<VersionTier, Int>()
        ordered.filter { copy -> seen.merge(versionTier(copy), 1, Int::plus)!! <= view.perTier }
    }
    return ArrangedVersions(capped + notices, copies.size, kept.size - pool.size)
}

/** The person's last chooser settings, kept across launches; a television never reads it. */
internal class VersionViewStore(context: Context) {
    private val store = context.getSharedPreferences("video-version-view", Context.MODE_PRIVATE)

    fun read(): VersionView = VersionView(
        tier = VersionTier.entries.firstOrNull { it.name == store.getString("tier", null) },
        order = VersionOrder.entries.firstOrNull { it.name == store.getString("order", null) } ?: VersionOrder.Best,
        cachedOnly = store.getBoolean("cachedOnly", true),
    )

    fun write(view: VersionView) {
        store.edit()
            .putString("tier", view.tier?.name ?: "")
            .putString("order", view.order.name)
            .putBoolean("cachedOnly", view.cachedOnly)
            .apply()
    }
}
