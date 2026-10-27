package net.kdhmedia.bobobooks.ui

import org.junit.Assert.assertEquals
import org.junit.Test

class TvHomeEntryFocusTest {
    @Test
    fun emptyLibraryRailAlwaysFallsBackToSettings() {
        assertEquals(
            TvHomeEntryFocus.Settings,
            effectiveTvHomeEntryFocus(TvHomeEntryFocus.Library, hasLibraries = false),
        )
        assertEquals(
            TvHomeEntryFocus.Settings,
            effectiveTvHomeEntryFocus(TvHomeEntryFocus.Settings, hasLibraries = false),
        )
    }

    @Test
    fun populatedLibraryRailPreservesTheRememberedEntry() {
        assertEquals(
            TvHomeEntryFocus.Library,
            effectiveTvHomeEntryFocus(TvHomeEntryFocus.Library, hasLibraries = true),
        )
        assertEquals(
            TvHomeEntryFocus.Settings,
            effectiveTvHomeEntryFocus(TvHomeEntryFocus.Settings, hasLibraries = true),
        )
    }
}
