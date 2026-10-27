package net.kdhmedia.bobobooks.ui

import java.io.File
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TvHomeRouteEfficiencySourceTest {
    private val source = File("src/main/java/net/kdhmedia/bobobooks/ui/TvHomeRoute.kt").readText()

    @Test
    fun `tv home observes only selector state instead of the complete catalogue`() {
        assertTrue(source.contains(".map { state -> state.shellProjection() }"))
        assertTrue(source.contains(".distinctUntilChanged()"))
        assertFalse(source.contains("val library by libraryViewModel.state.collectAsStateWithLifecycle()"))
    }
}
