package net.kdhmedia.bobobooks.catalogue

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class BookSummaryParserTest {
    @Test fun `catalogue progress is retained for ordinary publication cards`() {
        val book = JSONObject("""{"id":"one","library_id":"books","title":"One","reading_progress":{"fraction":0.48,"finished":false}}""").toBookSummary()
        assertEquals(0.48, requireNotNull(book.readingFraction), 0.0001)
        assertFalse(book.finished)
    }

    @Test fun `continue reading response uses its top level progress`() {
        val book = JSONObject("""{"id":"one","library_id":"books","title":"One","fraction":0.72,"finished":true}""").toBookSummary()
        assertEquals(0.72, requireNotNull(book.readingFraction), 0.0001)
        assertTrue(book.finished)
    }
}
