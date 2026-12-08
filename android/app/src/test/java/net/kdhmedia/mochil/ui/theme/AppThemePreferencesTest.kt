package net.kdhmedia.mochil.ui.theme

import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class AppThemePreferencesTest {
    private fun stored(palette: String?) = RuntimeEnvironment.getApplication().let { context ->
        context.getSharedPreferences("appearance", 0).edit().clear().apply { palette?.let { putString("palette", it) }; putString("mode", "Dark"); putBoolean("reduce_motion", true) }.commit()
        AppThemePreferences(context).load()
    }

    @Test fun everyCanonicalPaletteIsOfferedInTokenOrder() =
        assertEquals(listOf("mochil", "kiln", "magenta-cream", "dusk", "mocha", "latte", "eink"), AppPalette.entries.map { it.id })

    @Test fun aFreshInstallStartsOnTheReferenceTheme() {
        // The web and the server both default to Dusk (tokens.json meta.reference_theme); a phone that started on
        // Ember while the browser showed Dusk was the parity gap this closes.
        assertEquals("dusk", stored(null).palette.id)
        assertEquals(AppPalette.Dusk, stored(null).palette)
    }

    @Test fun aSavedNocturneBecomesTideAndKeepsTheOtherSettings() {
        val loaded = stored("Nocturne")
        assertEquals(AppPalette.Tide, loaded.palette)
        assertEquals(AppThemeMode.Dark, loaded.mode)
        assertEquals(true, loaded.reduceMotion)
    }

    @Test fun otherPalettesAndMissingValuesAreUnchanged() {
        assertEquals(AppPalette.EInk, stored("Paper").palette)
        assertEquals(AppPalette.EInk, stored("EInk").palette)
        assertEquals(AppPalette.MagentaCream, stored("MagentaCream").palette)
        assertEquals(AppPalette.Dusk, stored("Garbage").palette)
    }

    @Test fun namesSavedBeforeTheRenameStillResolve() {
        // Espresso and Kiln were the enum names before the two families were reworked.
        assertEquals(AppPalette.Ember, stored("Espresso").palette)
        assertEquals(AppPalette.Tide, stored("Kiln").palette)
    }

    @Test fun theWebIdsAreTheIdsTheAppStoresAndLoads() {
        for (palette in AppPalette.entries) {
            assertEquals(palette, stored(palette.id).palette)
            assertEquals(palette, stored(palette.name).palette)
        }
    }

    @Test fun theNewPalettesResolveWithoutAnyKotlinName() {
        // Nothing maps "dusk", "mocha" or "latte" by hand: they come from the generated table, and the web's retired
        // catppuccin names come from the same legacy map the browser uses.
        assertEquals(AppPalette.Dusk, stored("dusk").palette)
        assertEquals(AppPalette.Mocha, stored("mocha").palette)
        assertEquals(AppPalette.Latte, stored("latte").palette)
        assertEquals(AppPalette.Mocha, stored("catppuccin-mocha").palette)
        assertEquals(AppPalette.Latte, stored("catppuccin-latte").palette)
    }

    @Test fun aSingleModePaletteIsDescribedAsSuch() {
        assertEquals(false, AppPalette.Mocha.definesLight)
        assertEquals(true, AppPalette.Mocha.definesDark)
        assertEquals(true, AppPalette.Latte.definesLight)
        assertEquals(false, AppPalette.Latte.definesDark)
    }
}
