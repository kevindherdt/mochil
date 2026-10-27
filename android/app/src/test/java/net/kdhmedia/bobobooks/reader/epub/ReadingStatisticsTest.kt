package net.kdhmedia.bobobooks.reader.epub

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ReadingStatisticsTest {
    @Test fun durationLabelsStayCompact() {
        assertNull(readingDurationLabel(null))
        assertNull(readingDurationLabel(0))
        assertEquals("1 min", readingDurationLabel(10_000))
        assertEquals("1 hr 5 min", readingDurationLabel(65 * 60_000L))
        assertEquals("12 sec", positionDurationLabel(12_000))
    }

    @Test fun persistentFooterLabelsAreIndependentlySelectable() {
        val statistics = ReadingStatistics(chapterRemainingMillis = 12 * 60_000L, bookRemainingMillis = 65 * 60_000L)
        assertEquals(listOf("Chapter 12 min"), persistentReadingLabels(statistics, showChapter = true, showBook = false))
        assertEquals(listOf("Chapter 12 min", "Book 1 hr 5 min"), persistentReadingLabels(statistics, showChapter = true, showBook = true))
        assertEquals(listOf("Book learning pace"), persistentReadingLabels(ReadingStatistics(), showChapter = false, showBook = true))
    }

    @Test fun persistentFooterCanBeEnabledWithoutProgressBar() {
        assertEquals(false, persistentFooterEnabled(showProgress = false, showChapter = false, showBook = false))
        assertEquals(true, persistentFooterEnabled(showProgress = false, showChapter = true, showBook = false))
        assertEquals(true, persistentFooterEnabled(showProgress = false, showChapter = false, showBook = true))
    }
}
