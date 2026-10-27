package net.kdhmedia.bobobooks.reader

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

class FixedLayoutLocalProgressStoreTest {
    @Test fun `PDF and comic positions remain isolated in their existing stores`() {
        assertEquals("pdf_reader", FixedLayoutReaderKind.Pdf.preferencesName)
        assertEquals("comic_reader", FixedLayoutReaderKind.Comic.preferencesName)
        assertNotEquals(FixedLayoutReaderKind.Pdf.preferencesName, FixedLayoutReaderKind.Comic.preferencesName)
    }

    @Test fun `fixed layout page keys remain backward compatible`() {
        assertEquals("page:library:book", fixedLayoutPageKey("library:book"))
    }
}
