package net.kdhmedia.mochil.ui

import net.kdhmedia.mochil.catalogue.BookSummary
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/**
 * The two lines a library card adds to its artwork. They follow the mock-up's card, minus its habit of
 * labelling everything "AI": a pill names the state or the format of that one book, and the progress line
 * only appears when there is progress to show.
 */
class BookCardTextTest {
    private fun book(
        format: String = "epub",
        fraction: Double? = null,
        finished: Boolean = false,
        readAlong: Boolean = false,
        status: String = "",
    ) = BookSummary(
        id = "one", libraryId = "books", title = "Neuromancer", authors = listOf("William Gibson"),
        series = "", seriesIndex = null, format = format, mediaType = "application/epub+zip", language = "en",
        description = "", size = 1, readingFraction = fraction, finished = finished, readAlong = readAlong, status = status,
    )

    /** The foot says where the reader is; a card with nothing else to add gets no pill at all. */
    @Test
    fun `an untouched book carries no pill`() {
        assertEquals("", bookCardTag(book()))
        assertNull(bookProgressLabel(book()))
    }

    @Test
    fun `a narrated book says so, not that some model is involved`() {
        assertEquals("Narrated", bookCardTag(book(readAlong = true, fraction = .3)))
    }

    /** Progress lives on the artwork; repeating it as "In progress" was the same fact twice. */
    @Test
    fun `progress is printed over the artwork and not repeated in a pill`() {
        val reading = book(fraction = .72)
        assertEquals("72% read", bookProgressLabel(reading))
        assertEquals("", bookCardTag(reading))
    }

    @Test
    fun `a finished book is complete on the artwork`() {
        assertEquals("Read", bookProgressLabel(book(fraction = .98, finished = true)))
        assertEquals("", bookCardTag(book(fraction = .98, finished = true)))
    }

    @Test
    fun `a parked book keeps its own word`() {
        assertEquals("On hold", bookCardTag(book(status = "on_hold")))
        assertEquals("Dropped", bookCardTag(book(status = "dropped")))
    }

    /** A file extension is not something a reader scans for; the pill stays in the reader's words. */
    @Test
    fun `a comic is still just something to read`() {
        assertEquals("", bookCardTag(book(format = "cbz")))
        assertEquals("", bookCardTag(book(format = "")))
    }
}
