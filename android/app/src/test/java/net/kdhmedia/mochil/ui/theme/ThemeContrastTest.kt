package net.kdhmedia.mochil.ui.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The shared theme tokens are read by both the phone scheme and the TV (cinema) scheme. Every palette
 * and mode must keep body, secondary and control text above the WCAG AA ratios on both surfaces after
 * a token change; a retuned palette that reads on the web but not in Compose fails here.
 */
class ThemeContrastTest {
    private fun contrast(a: Color, b: Color): Double {
        val la = a.luminance().toDouble()
        val lb = b.luminance().toDouble()
        return (maxOf(la, lb) + 0.05) / (minOf(la, lb) + 0.05)
    }

    private fun assertContrast(label: String, a: Color, b: Color, minimum: Double) {
        val ratio = contrast(a, b)
        assertTrue("$label is ${"%.2f".format(ratio)}:1, needs $minimum:1", ratio >= minimum)
    }

    private fun checkScheme(name: String, scheme: ColorScheme, mutedOnRaisedMinimum: Double = 4.5) {
        assertContrast("$name body text on background", scheme.onBackground, scheme.background, 4.5)
        assertContrast("$name body text on surface", scheme.onSurface, scheme.surface, 4.5)
        assertContrast("$name secondary text on background", scheme.onSurfaceVariant, scheme.background, 4.5)
        assertContrast("$name secondary text on surface", scheme.onSurfaceVariant, scheme.surface, 4.5)
        assertContrast("$name secondary text on raised", scheme.onSurfaceVariant, scheme.surfaceVariant, mutedOnRaisedMinimum)
        assertContrast("$name button label on accent", scheme.onPrimary, scheme.primary, 4.5)
        assertContrast("$name accent on background", scheme.primary, scheme.background, 3.0)
        assertContrast("$name line on background", scheme.outlineVariant, scheme.background, 3.0)
    }

    private fun pairs(): List<Pair<AppPalette, Boolean>> = AppPalette.entries.flatMap { palette ->
        buildList {
            if (palette.definesDark) add(palette to true)
            if (palette.definesLight) add(palette to false)
        }
    }

    @Test
    fun `every phone palette keeps readable text on every surface`() {
        for ((palette, dark) in pairs()) {
            val tokens = palette.tokens.mode(dark)
            val scheme = paletteScheme(palette, dark)
            checkScheme("$palette dark=$dark", scheme)
            assertContrast("$palette dark=$dark error text on background", Color(tokens.error), scheme.background, 4.5)
            assertContrast("$palette dark=$dark success on background", Color(tokens.success), scheme.background, 3.0)
        }
    }

    @Test
    fun `every television palette keeps readable text on the darkened cinema scheme`() {
        for (palette in AppPalette.entries) {
            val scheme = paletteScheme(palette, dark = true).asCinema()
            // The cinema treatment pushes every palette dark, so all its text uses light-theme contrast.
            checkScheme("TV $palette", scheme)
            assertContrast("TV $palette accent on surface", scheme.primary, scheme.surface, 3.0)
        }
    }
}
