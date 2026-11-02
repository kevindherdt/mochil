package net.kdhmedia.bobobooks.ui

import net.kdhmedia.bobobooks.catalogue.PublicationGrouping
import org.junit.Assert.assertEquals
import org.junit.Test

class PublicationTabLabelTest {
    @Test
    fun theTabsUseTheWebNames() {
        assertEquals("Discover", publicationTabLabel(PublicationGrouping.Continue))
        assertEquals("All", publicationTabLabel(PublicationGrouping.Books))
        assertEquals("Series", publicationTabLabel(PublicationGrouping.Series))
    }
}
