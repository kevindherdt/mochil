package net.kdhmedia.bobobooks.ui

import java.nio.file.Files
import java.nio.file.Paths
import org.junit.Assert.assertTrue
import org.junit.Test

class TvLibrarySafeAreaSourceTest {
    @Test
    fun libraryEdgeRailKeepsRemoteControlsOutOfTvOverscan() {
        val source = Files.readString(Paths.get("src/main/java/net/kdhmedia/bobobooks/ui/TvLibraryScreen.kt"))
        val rail = source.substringAfter("private fun TvLibraryEdgeRail").substringBefore("@Composable\nprivate fun TvLibraryHeader")

        assertTrue(rail.contains("Modifier.width(80.dp).fillMaxSize().padding(start = 24.dp)"))
    }
}
