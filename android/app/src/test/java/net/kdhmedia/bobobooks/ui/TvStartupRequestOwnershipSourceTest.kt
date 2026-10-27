package net.kdhmedia.bobobooks.ui

import java.io.File
import org.junit.Assert.assertTrue
import org.junit.Test

class TvStartupRequestOwnershipSourceTest {
    @Test fun `startup refresh paths reject overlapping requests`() {
        val dashboard = File("src/main/java/net/kdhmedia/bobobooks/dashboard/DashboardViewModel.kt").readText()
        val library = File("src/main/java/net/kdhmedia/bobobooks/catalogue/LibraryViewModel.kt").readText()
        assertTrue(dashboard.contains("if (refreshInFlight) return"))
        assertTrue(dashboard.contains("refreshInFlight = false"))
        assertTrue(library.contains("mutableState.value.initialLoading ||"))
    }
}
