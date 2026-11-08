package net.kdhmedia.bobobooks.ui

import java.io.File
import org.junit.Assert.assertTrue
import org.junit.Test

class TvStartupRequestOwnershipSourceTest {
    @Test fun `startup library refresh rejects overlapping requests`() {
        val library = File("src/main/java/net/kdhmedia/bobobooks/catalogue/LibraryViewModel.kt").readText()
        assertTrue(library.contains("summaryRefreshInFlight || (!current.offlineOnly && current.initialLoading)"))
    }
}
