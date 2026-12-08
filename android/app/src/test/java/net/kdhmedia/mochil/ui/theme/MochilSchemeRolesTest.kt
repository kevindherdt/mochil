package net.kdhmedia.mochil.ui.theme

import androidx.compose.ui.graphics.Color
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

/**
 * The web paints a card border with `--color-line` and the text on an accent fill with `--color-accent-ink`. Compose
 * had no role for either, so the first settled for Material's default grey and the second for the page colour. The kit
 * reads them from outlineVariant and onPrimary, and these pin that each palette and mode gets its own token value.
 *
 * Iterating [AppPalette.entries] rather than a literal list is the point: a palette added to tokens.json is checked
 * here on the next run, and a mode it does not define is skipped rather than compared against a faked half.
 */
class MochilSchemeRolesTest {
    private fun tokens(palette: AppPalette, dark: Boolean): GeneratedTokens.Mode = palette.tokens.mode(dark)

    /** Every (palette, dark) pair the palette can actually be asked for, so Mocha is never checked as a light theme. */
    private fun pairs(): List<Pair<AppPalette, Boolean>> = AppPalette.entries.flatMap { palette ->
        buildList {
            if (palette.definesDark) add(palette to true)
            if (palette.definesLight) add(palette to false)
        }
    }

    @Test fun `outlineVariant is the line token in every palette and mode`() {
        for ((palette, dark) in pairs()) {
            assertEquals("$palette dark=$dark", Color(tokens(palette, dark).line), paletteScheme(palette, dark).outlineVariant)
        }
    }

    @Test fun `onPrimary is the accent ink token in every palette and mode`() {
        for ((palette, dark) in pairs()) {
            assertEquals("$palette dark=$dark", Color(tokens(palette, dark).accentInk), paletteScheme(palette, dark).onPrimary)
        }
    }

    @Test fun `a swatch shows the page colour of its palette, which is not the accent`() {
        for ((palette, dark) in pairs()) {
            assertEquals("$palette dark=$dark", Color(tokens(palette, dark).bg), palette.backdrop(dark))
            assertNotEquals("$palette dark=$dark", palette.backdrop(dark), palette.swatch(dark))
        }
    }

    @Test fun `every canonical palette is offered, and each one paints a background of its own`() {
        assertEquals(GeneratedTokens.palettes.map { it.id }, AppPalette.entries.map { it.id })
        val backdrops = AppPalette.entries.map { it.backdrop(dark = true) }
        assertEquals("two palettes share a backdrop", backdrops.size, backdrops.distinct().size)
    }
}
