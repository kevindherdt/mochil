package net.kdhmedia.mochil.ui

import java.io.File
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Source-level checks for the TV coordinator pieces that are hard to drive end-to-end in a unit test:
 * switching the selected library must drop the previous video state, and the shared connection hub must
 * ask for focus when it opens and remember the row that was left.
 */
class TvAuditDec24SourceTest {
    private fun source(name: String) = sequenceOf(
        File("src/main/java/net/kdhmedia/mochil/ui/$name"),
        File("app/src/main/java/net/kdhmedia/mochil/ui/$name"),
        File("android/app/src/main/java/net/kdhmedia/mochil/ui/$name"),
        File("src/main/java/net/kdhmedia/mochil/video/$name"),
        File("app/src/main/java/net/kdhmedia/mochil/video/$name"),
        File("android/app/src/main/java/net/kdhmedia/mochil/video/$name"),
    ).first(File::isFile).readText()

    @Test fun `switching the selected TV library clears stale video state first`() {
        val app = source("TvConnectedApp.kt")
        val select = app.substringAfter("val selectLibrary: (LibrarySummary) -> Unit = {" ).substringBefore("val playVideo")
        assertTrue("selectLibrary must notice the selected library changed",
            select.contains("libraryViewModel.state.value.selected?.id != selected.id"))
        assertTrue("selectLibrary must clear the previous library's video state", select.contains("videoViewModel.clearLibrary()"))
        assertTrue("the old video state must be cleared before the new library opens",
            select.indexOf("videoViewModel.clearLibrary()") < select.indexOf("videoViewModel.open("))
    }

    @Test fun `clearing or changing a video library cancels pending play and version jobs`() {
        val vm = source("VideoViewModel.kt")
        val clear = vm.substringAfter("fun clearLibrary()").substringBefore("fun openShow")
        val helper = vm.substringAfter("private fun cancelPendingPlayback()").substringBefore("fun openShow")
        assertTrue("clearLibrary cancels a pending play/version lookup", clear.contains("cancelPendingPlayback()"))
        assertTrue("the cancellation helper cancels a pending play", helper.contains("playbackJob?.cancel()"))
        assertTrue("the cancellation helper cancels a pending version lookup", helper.contains("versionJob?.cancel()"))
        val open = vm.substringAfter("fun open(libraryId: String, kind: String)").substringBefore("fun openRoot")
        assertTrue("open cancels a pending play/version lookup when the library changes", open.contains("cancelPendingPlayback()"))
    }

    @Test fun `the TV connection hub requests focus on entry and remembers the row left`() {
        val hub = source("ConnectedConnectionHub.kt")
        assertTrue("the hub exposes its entry focus target", hub.contains("initialFocusKey"))
        assertTrue("the hub asks for entry focus on TV", hub.contains("focusOnOpen"))
        val rows = source("JellyfinCatalogRows.kt")
        assertTrue("catalog rows can be requested by key", rows.contains("focusRequester"))
        assertTrue("catalog rows request focus when the hub opens", rows.contains("requestFocusSoon"))
        assertTrue("catalog rows report which row holds focus", rows.contains("onFocusChanged"))
        val route = source("TvLibraryRoute.kt")
        assertTrue("the TV route restores the row the viewer left", route.contains("gridPositions.focusedItem"))
        assertTrue("the TV route records the row the viewer focused", route.contains("gridPositions.focus"))
    }
}
