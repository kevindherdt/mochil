package net.kdhmedia.mochil.ui.theme

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private class FakeRemote(var theme: RemoteTheme? = RemoteTheme("dusk", "dark", listOf("dark", "light")), var accepts: Boolean = true) : ThemeRemote {
    val puts = mutableListOf<Pair<String, String>>()
    var onFetch: suspend () -> Unit = {}
    override suspend fun fetch(): RemoteTheme? { val answer = theme; onFetch(); return answer }
    override suspend fun put(palette: String, mode: String): Boolean {
        puts += palette to mode
        if (accepts) theme = RemoteTheme(palette, mode, emptyList())
        return accepts
    }
}

private class FakeState(override var pendingPalette: String? = null, override var everSynced: Boolean = false) : ThemeSyncState

class ThemeSyncTest {
    private fun selection(palette: AppPalette, mode: AppThemeMode = AppThemeMode.System) = AppThemeSelection(palette, mode)
    private fun sync(remote: FakeRemote, state: FakeState, own: Boolean = false) = ThemeSync(remote, state) { own }

    @Test fun aServerChangeIsAdoptedAndTheModeIsLeftAlone() = runBlocking {
        val remote = FakeRemote(RemoteTheme("latte", "light", listOf("light")))
        val state = FakeState(everSynced = true)
        val current = selection(AppPalette.Dusk, AppThemeMode.Dark)
        assertEquals(AppPalette.Latte, sync(remote, state).reconcile({ current }, eInkDevice = false))
        assertTrue(remote.puts.isEmpty())
    }

    @Test fun anUnchangedAccountLeavesTheDeviceAlone() = runBlocking {
        val state = FakeState(everSynced = true)
        assertNull(sync(FakeRemote(), state).reconcile({ selection(AppPalette.Dusk) }, false))
    }

    @Test fun anOfflinePickIsKeptAndSentOnTheNextFetch() = runBlocking {
        val remote = FakeRemote(accepts = false)
        val state = FakeState(everSynced = true)
        val sync = sync(remote, state)
        sync.picked(AppPalette.Mocha, AppThemeMode.System)
        assertEquals("mocha", state.pendingPalette)
        // Still offline: a fetch must not overwrite the pick, and must not clear it.
        remote.theme = RemoteTheme("dusk", "dark", emptyList())
        assertNull(sync.reconcile({ selection(AppPalette.Mocha) }, false))
        assertEquals("mocha", state.pendingPalette)
        // Back online: the pick is delivered, then the pending mark clears.
        remote.accepts = true
        assertNull(sync.reconcile({ selection(AppPalette.Mocha) }, false))
        assertNull(state.pendingPalette)
        assertEquals("mocha", remote.puts.last().first)
        assertEquals("dark", remote.puts.last().second) // Mocha defines no light, so "follow device" is sent as dark
    }

    @Test fun aPickMadeWhileTheFetchIsInFlightIsNotOverwritten() = runBlocking {
        val remote = FakeRemote(RemoteTheme("latte", "light", listOf("light")))
        val state = FakeState(everSynced = true)
        var current = selection(AppPalette.Dusk)
        remote.onFetch = { current = selection(AppPalette.Mocha); state.pendingPalette = "mocha" }
        assertNull(sync(remote, state).reconcile({ current }, false))
        assertEquals("mocha", state.pendingPalette)
    }

    @Test fun aPickAcceptedWhileTheFetchIsInFlightIsNotOverwrittenByTheStaleAnswer() = runBlocking {
        val remote = FakeRemote(RemoteTheme("latte", "light", listOf("light")))
        val state = FakeState(everSynced = true)
        var current = selection(AppPalette.Dusk, AppThemeMode.Dark)
        val liveSync = sync(remote, state)
        remote.onFetch = {
            current = selection(AppPalette.Mocha, AppThemeMode.Dark)
            liveSync.picked(AppPalette.Mocha, AppThemeMode.Dark)
        }
        assertNull(liveSync.reconcile({ current }, false))
        assertEquals(AppPalette.Mocha, current.palette)
        assertNull(state.pendingPalette)
        assertEquals("mocha", remote.puts.single().first)
    }

    @Test fun anEInkDeviceKeepsItsPaletteWhateverTheAccountChose() = runBlocking {
        val state = FakeState(everSynced = true)
        assertNull(sync(FakeRemote(), state).reconcile({ selection(AppPalette.EInk) }, eInkDevice = true))
        // A phone that merely chose the e-ink palette is not an e-ink device and follows the account.
        assertEquals(AppPalette.Dusk, sync(FakeRemote(), state).reconcile({ selection(AppPalette.EInk) }, eInkDevice = false))
    }

    @Test fun aPaletteThisBuildHasNoTokensForIsIgnored() = runBlocking {
        val remote = FakeRemote(RemoteTheme("from-the-future", "dark", emptyList()))
        assertNull(sync(remote, FakeState(everSynced = true)).reconcile({ selection(AppPalette.Dusk) }, false))
    }

    @Test fun anUnreachableServerChangesNothing() = runBlocking {
        val state = FakeState(everSynced = true)
        assertNull(sync(FakeRemote(theme = null), state).reconcile({ selection(AppPalette.Tide) }, false))
        assertFalse(state.pendingPalette != null)
    }

    @Test fun anInstallThatAlreadyHadAPaletteSendsItInsteadOfAdoptingTheAccounts() = runBlocking {
        val remote = FakeRemote(RemoteTheme("dusk", "dark", emptyList()))
        val state = FakeState()
        assertNull(sync(remote, state, own = true).reconcile({ selection(AppPalette.Tide) }, false))
        assertEquals("kiln", remote.puts.single().first)
        assertTrue(state.everSynced)
    }

    @Test fun aFreshInstallAdoptsTheAccountsPalette() = runBlocking {
        val remote = FakeRemote(RemoteTheme("magenta-cream", "light", listOf("dark", "light")))
        val state = FakeState()
        assertEquals(AppPalette.MagentaCream, sync(remote, state, own = false).reconcile({ selection(AppPalette.Dusk) }, false))
        assertTrue(state.everSynced)
    }
}
