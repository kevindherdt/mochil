package net.kdhmedia.bobobooks.reader.epub

import android.content.Context
import java.time.LocalDate
import org.json.JSONObject

data class ReadingStatistics(
    val totalReadingMillis: Long = 0,
    val todayReadingMillis: Long = 0,
    val positionChanges: Int = 0,
    val averagePositionMillis: Long? = null,
    val bookRemainingMillis: Long? = null,
    val chapterRemainingMillis: Long? = null,
)

internal data class ReadingStatisticsState(
    val totalReadingMillis: Long = 0,
    val todayKey: String = "",
    val todayReadingMillis: Long = 0,
    val positionChanges: Int = 0,
    val averagePositionMillis: Double = 0.0,
    val secondsPerBookFraction: Double = 0.0,
    val bookSamples: Int = 0,
    val secondsPerChapterFraction: Double = 0.0,
    val chapterSamples: Int = 0,
    val lastAtMillis: Long = 0,
    val lastTotalProgression: Double? = null,
    val lastChapterProgression: Double? = null,
    val lastHref: String = "",
)

class ReadingStatisticsStore(context: Context) {
    private val preferences = context.getSharedPreferences("epub_reading_statistics", Context.MODE_PRIVATE)

    fun record(publicationKey: String, totalProgression: Double?, chapterProgression: Double?, href: String, nowMillis: Long = System.currentTimeMillis()): ReadingStatistics {
        val today = LocalDate.now().toString()
        val previous = decode(preferences.getString(publicationKey, null)).let {
            if (it.todayKey == today) it else it.copy(todayKey = today, todayReadingMillis = 0)
        }
        val elapsed = nowMillis - previous.lastAtMillis
        val activeElapsed = elapsed.takeIf { previous.lastAtMillis > 0 && it in MIN_ACTIVE_INTERVAL_MS..MAX_ACTIVE_INTERVAL_MS } ?: 0
        val moved = positionChanged(previous, totalProgression, chapterProgression, href)
        val totalDelta = positiveDelta(previous.lastTotalProgression, totalProgression)
        val chapterDelta = if (previous.lastHref == href) positiveDelta(previous.lastChapterProgression, chapterProgression) else null
        val updated = previous.copy(
            totalReadingMillis = previous.totalReadingMillis + activeElapsed,
            todayReadingMillis = previous.todayReadingMillis + activeElapsed,
            positionChanges = previous.positionChanges + if (moved && activeElapsed > 0) 1 else 0,
            averagePositionMillis = if (moved && activeElapsed > 0) smooth(previous.averagePositionMillis, activeElapsed.toDouble()) else previous.averagePositionMillis,
            secondsPerBookFraction = rate(previous.secondsPerBookFraction, activeElapsed, totalDelta),
            bookSamples = previous.bookSamples + if (activeElapsed > 0 && totalDelta != null) 1 else 0,
            secondsPerChapterFraction = rate(previous.secondsPerChapterFraction, activeElapsed, chapterDelta),
            chapterSamples = previous.chapterSamples + if (activeElapsed > 0 && chapterDelta != null) 1 else 0,
            lastAtMillis = nowMillis,
            lastTotalProgression = totalProgression?.takeIf(Double::isFinite)?.coerceIn(0.0, 1.0),
            lastChapterProgression = chapterProgression?.takeIf(Double::isFinite)?.coerceIn(0.0, 1.0),
            lastHref = href,
        )
        preferences.edit().putString(publicationKey, encode(updated).toString()).apply()
        return updated.snapshot()
    }

    fun snapshot(publicationKey: String): ReadingStatistics = decode(preferences.getString(publicationKey, null)).snapshot()

    private fun ReadingStatisticsState.snapshot(): ReadingStatistics = ReadingStatistics(
        totalReadingMillis = totalReadingMillis,
        todayReadingMillis = if (todayKey == LocalDate.now().toString()) todayReadingMillis else 0,
        positionChanges = positionChanges,
        averagePositionMillis = averagePositionMillis.takeIf { positionChanges >= MIN_ESTIMATE_SAMPLES }?.toLong(),
        bookRemainingMillis = estimate(secondsPerBookFraction, bookSamples, lastTotalProgression),
        chapterRemainingMillis = estimate(secondsPerChapterFraction, chapterSamples, lastChapterProgression),
    )

    private fun estimate(secondsPerFraction: Double, samples: Int, progression: Double?): Long? {
        if (samples < MIN_ESTIMATE_SAMPLES || secondsPerFraction <= 0 || progression == null) return null
        return (secondsPerFraction * (1.0 - progression.coerceIn(0.0, 1.0)) * 1_000).toLong().coerceAtLeast(0)
    }

    private fun positionChanged(previous: ReadingStatisticsState, total: Double?, chapter: Double?, href: String): Boolean =
        previous.lastAtMillis > 0 && (previous.lastHref != href || previous.lastTotalProgression != total || previous.lastChapterProgression != chapter)

    private fun positiveDelta(previous: Double?, current: Double?): Double? {
        if (previous == null || current == null || !current.isFinite()) return null
        return (current - previous).takeIf { it > MIN_PROGRESS_DELTA && it <= MAX_PROGRESS_DELTA }
    }

    private fun rate(previous: Double, elapsedMillis: Long, delta: Double?): Double {
        if (elapsedMillis <= 0 || delta == null) return previous
        return smooth(previous, elapsedMillis / 1_000.0 / delta)
    }

    private fun smooth(previous: Double, sample: Double): Double = if (previous <= 0) sample else previous * 0.75 + sample * 0.25

    private fun encode(value: ReadingStatisticsState) = JSONObject().apply {
        put("total", value.totalReadingMillis); put("today_key", value.todayKey); put("today", value.todayReadingMillis)
        put("turns", value.positionChanges); put("average", value.averagePositionMillis)
        put("book_rate", value.secondsPerBookFraction); put("book_samples", value.bookSamples)
        put("chapter_rate", value.secondsPerChapterFraction); put("chapter_samples", value.chapterSamples)
        put("last_at", value.lastAtMillis); put("last_total", value.lastTotalProgression); put("last_chapter", value.lastChapterProgression); put("last_href", value.lastHref)
    }

    private fun decode(encoded: String?): ReadingStatisticsState = runCatching {
        val json = JSONObject(encoded ?: return@runCatching ReadingStatisticsState())
        ReadingStatisticsState(
            json.optLong("total"), json.optString("today_key"), json.optLong("today"), json.optInt("turns"), json.optDouble("average"),
            json.optDouble("book_rate"), json.optInt("book_samples"), json.optDouble("chapter_rate"), json.optInt("chapter_samples"),
            json.optLong("last_at"), json.optDouble("last_total").takeIf { json.has("last_total") && it.isFinite() },
            json.optDouble("last_chapter").takeIf { json.has("last_chapter") && it.isFinite() }, json.optString("last_href"),
        )
    }.getOrDefault(ReadingStatisticsState())

    private companion object {
        const val MIN_ACTIVE_INTERVAL_MS = 500L
        const val MAX_ACTIVE_INTERVAL_MS = 120_000L
        const val MIN_ESTIMATE_SAMPLES = 3
        const val MIN_PROGRESS_DELTA = 0.000001
        const val MAX_PROGRESS_DELTA = 0.25
    }
}

internal fun readingDurationLabel(millis: Long?): String? {
    if (millis == null || millis <= 0) return null
    val minutes = ((millis + 30_000) / 60_000).coerceAtLeast(1)
    return if (minutes < 60) "$minutes min" else "${minutes / 60} hr ${minutes % 60} min"
}

internal fun positionDurationLabel(millis: Long?): String? {
    if (millis == null || millis <= 0) return null
    return if (millis < 60_000) "${((millis + 500) / 1_000).coerceAtLeast(1)} sec" else readingDurationLabel(millis)
}
