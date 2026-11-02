package net.kdhmedia.bobobooks.ui

import net.kdhmedia.bobobooks.catalogue.PublicationGrouping
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PublicationViewSheetTest {
    @Test
    fun allBooksIsOnForBothItsOrdersAndTheOldRecentView() {
        assertTrue(publicationShowSelected(PublicationGrouping.Books, PublicationGrouping.Books))
        assertTrue(publicationShowSelected(PublicationGrouping.Recent, PublicationGrouping.Books))
        assertFalse(publicationShowSelected(PublicationGrouping.Series, PublicationGrouping.Books))
    }

    @Test
    fun theChoicesAreNamedForWhatYouSee() {
        assertEquals(listOf("Series", "Authors", "All books", "Collections", "In progress"), publicationShowChoices.map(::publicationShowLabel))
        assertEquals(listOf("Title", "Author", "Series", "Recently added"), publicationSortChoices.map { it.second })
    }
}
