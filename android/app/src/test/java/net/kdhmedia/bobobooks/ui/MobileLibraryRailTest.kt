package net.kdhmedia.bobobooks.ui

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
}
