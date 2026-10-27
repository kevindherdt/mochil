package net.kdhmedia.bobobooks.ui

import java.io.File
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MobileDashboardRouteSourceTest {
    private fun source(name: String) = sequenceOf(
        File("src/main/java/net/kdhmedia/bobobooks/ui/$name"),
        File("app/src/main/java/net/kdhmedia/bobobooks/ui/$name"),
        File("android/app/src/main/java/net/kdhmedia/bobobooks/ui/$name"),
    ).first(File::isFile).readText()

    @Test fun `dashboard state is collected only inside the Home destination`() {
        val root = source("BoboBooksApp.kt")
        val home = source("MobileDashboardRoute.kt")

        assertFalse(
            "app root still collects dashboard state",
            root.contains("dashboardViewModel.state.collectAsStateWithLifecycle"),
        )
        assertTrue(
            "Home route does not own dashboard state",
            home.contains("dashboardViewModel.state.collectAsStateWithLifecycle"),
        )
        assertTrue(root.contains("MobileDashboardRoute("))
    }
}
