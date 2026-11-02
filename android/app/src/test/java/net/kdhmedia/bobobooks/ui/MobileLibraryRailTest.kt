package net.kdhmedia.bobobooks.ui

import net.kdhmedia.bobobooks.catalogue.LibrarySummary
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MobileLibraryRailTest {
    @Test fun homeAndLibraryCanNeverBothBeSelected() {
        assertFalse(isRailLibrarySelected(MobileShellDestination.Home, "books", "books"))
        assertTrue(isRailLibrarySelected(MobileShellDestination.Library, "books", "books"))
        assertFalse(isRailLibrarySelected(MobileShellDestination.Library, "books", "manga"))
        assertFalse(isRailLibrarySelected(MobileShellDestination.Settings, "books", "books"))
    }

    @Test fun selectedIndexAccountsForTheHomeDestination() {
        val libraries = listOf(
            LibrarySummary("books", "Books", "books", 4),
            LibrarySummary("music", "Music", "music", 8),
        )
        assertEquals(0, mobileRailSelectedIndex(MobileShellDestination.Home, "music", libraries, true, true))
        assertEquals(2, mobileRailSelectedIndex(MobileShellDestination.Library, "music", libraries, true, true))
        assertEquals(3, mobileRailSelectedIndex(MobileShellDestination.Collections, "music", libraries, true, true))
        assertEquals(4, mobileRailSelectedIndex(MobileShellDestination.Sources, "music", libraries, true, true))
        assertEquals(5, mobileRailSelectedIndex(MobileShellDestination.Settings, "music", libraries, true, true))
        assertEquals(-1, mobileRailSelectedIndex(MobileShellDestination.Library, "missing", libraries, true, true))
        assertEquals(-1, mobileRailSelectedIndex(MobileShellDestination.Collections, "music", libraries, false, true))
        assertEquals(3, mobileRailSelectedIndex(MobileShellDestination.Sources, "music", libraries, false, true))
    }
}
