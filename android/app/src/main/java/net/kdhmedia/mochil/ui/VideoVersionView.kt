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
    val byTier: Boolean = true,
) {
    companion object {
        /** A television has no controls for these, so it keeps every copy, uncapped, in the server's own order. */
        val Television = VersionView(cachedOnly = false, perTier = Int.MAX_VALUE, byTier = false)

        /** With no tier chosen each picture size lists at most this many, so a title with hundreds stays scannable. */
        const val PerTier = 25

        /** What the phone's "per size" control offers. */
        val PerTierChoices = listOf(10, 25, 50, 100)
    }
}

/** How many copies of one picture size are on screen out of how many the server listed. */
internal data class TierCount(val tier: VersionTier, val shown: Int, val total: Int)

/**
 * The rows the chooser draws and what was left out of them, so the heading can say "12 of 140" instead of silently
 * dropping the rest.
 */
internal data class ArrangedVersions(
    val rows: List<VideoPlaybackVersion>,
    val total: Int,
    val hiddenUncached: Int,
    val tiers: List<TierCount> = emptyList(),
) {
    val shown: Int get() = rows.count { it.playable }

    /** The sizes the cap cut short, as the heading's note: "4K 25 of 140 · 1080p 25 of 80". Empty when nothing was cut. */
    val capNote: String
        get() = tiers.filter { it.shown < it.total }.joinToString(" · ") { "${it.tier.label} ${it.shown} of ${it.total}" }

    /** The sentences the server gave for a title with no copy at all, once each. */
    val notices: List<String> get() = rows.filterNot { it.playable }.map { it.notice.ifBlank { it.label } }.filter { it.isNotBlank() }.distinct()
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
    val sizes = copies.groupingBy(::versionTier).eachCount()
    // With no tier chosen the list reads 4K, then 1080p, then 720p, then the rest, each capped, and the order the
    // person chose applies inside each group. A chosen tier is the whole list, uncapped. A television keeps one
    // flat list in the server's own order.
    val capped = view.tier == null
    val rows = when {
        capped && view.byTier -> {
            val grouped = ordered.groupBy(::versionTier)
            VersionTier.entries.flatMap { grouped[it].orEmpty().take(view.perTier) }
        }
        capped -> {
            val seen = mutableMapOf<VersionTier, Int>()
            ordered.filter { seen.merge(versionTier(it), 1, Int::plus)!! <= view.perTier }
        }
        else -> ordered
    }
    val shownBy = rows.groupingBy(::versionTier).eachCount()
    val counts = VersionTier.entries.filter { it in sizes }.map { TierCount(it, shownBy[it] ?: 0, sizes.getValue(it)) }
    return ArrangedVersions(rows + notices, copies.size, kept.size - pool.size, counts)
}

/** The person's last chooser settings, kept across launches; a television never reads it. */
internal class VersionViewStore(context: Context) {
    private val store = context.getSharedPreferences("video-version-view", Context.MODE_PRIVATE)

    fun read(): VersionView = VersionView(
        tier = VersionTier.entries.firstOrNull { it.name == store.getString("tier", null) },
        order = VersionOrder.entries.firstOrNull { it.name == store.getString("order", null) } ?: VersionOrder.Best,
        cachedOnly = store.getBoolean("cachedOnly", true),
        perTier = store.getInt("perTier", VersionView.PerTier).takeIf { it in VersionView.PerTierChoices } ?: VersionView.PerTier,
    )

    fun write(view: VersionView) {
        store.edit()
            .putString("tier", view.tier?.name ?: "")
            .putString("order", view.order.name)
            .putBoolean("cachedOnly", view.cachedOnly)
            .putInt("perTier", view.perTier)
            .apply()
    }
}
