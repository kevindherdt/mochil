package net.kdhmedia.bobobooks.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

class MediaKindStyleTest {
    private val kinds = listOf("books", "lightnovels", "manga", "comics", "movies", "tv", "anime", "music", "audiobooks", "podcasts")

    @Test
    fun everyKindOfLibraryHasItsOwnColour() {
        assertEquals(kinds.size, kinds.map { mediaKindStyle(it).color }.toSet().size)
    }

    @Test
    fun unknownAndMixedLibrariesFallBackToTheBookStyle() {
        assertEquals(mediaKindStyle("books"), mediaKindStyle("calibre"))
        assertEquals(mediaKindStyle("books"), mediaKindStyle("mixed"))
        assertNotEquals(mediaKindStyle("books"), mediaKindStyle("manga"))
    }
}
