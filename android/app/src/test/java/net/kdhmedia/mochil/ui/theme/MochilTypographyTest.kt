package net.kdhmedia.mochil.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.sp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class MochilTypographyTest {
    @get:Rule val compose = createComposeRule()

    @Test fun `body and label sizes come from the token scale`() {
        val type = mochilTypography()
        assertEquals(MochilFontSize.s16, type.bodyLarge.fontSize)
        assertEquals(MochilFontSize.s14, type.bodyMedium.fontSize)
        assertEquals(MochilFontSize.s12, type.bodySmall.fontSize)
        assertEquals(MochilFontSize.s12, type.labelMedium.fontSize)
        assertEquals(MochilFontSize.s11, type.labelSmall.fontSize)
    }

    @Test fun `chips and tabs are semibold like the web`() {
        val type = mochilTypography()
        assertEquals(FontWeight.SemiBold, type.labelMedium.fontWeight)
        assertEquals(FontWeight.SemiBold, type.labelLarge.fontWeight)
    }

    @Test fun `interface text is Source Sans and large headings are Newsreader`() {
        val type = mochilTypography()
        assertEquals(MochilFonts.ui, type.bodyMedium.fontFamily)
        assertEquals(MochilFonts.ui, type.titleSmall.fontFamily)
        assertEquals(MochilFonts.display, type.headlineSmall.fontFamily)
        assertEquals(MochilFonts.display, type.displaySmall.fontFamily)
        assertNotEquals(MochilFonts.ui, MochilFonts.display)
    }

    @Test fun `the phone theme uses the Mochil type`() {
        var phoneBody = 0.sp
        compose.setContent {
            MochilTheme(AppThemeSelection(), glow = false) { phoneBody = MaterialTheme.typography.bodyMedium.fontSize }
        }
        compose.waitForIdle()
        assertEquals(MochilFontSize.s14, phoneBody)
    }

    @Test fun `cinema keeps the ten-foot body size`() {
        var tvBody = 0.sp
        compose.setContent {
            MochilTheme(AppThemeSelection(), glow = false, cinema = true) { tvBody = MaterialTheme.typography.bodyMedium.fontSize }
        }
        compose.waitForIdle()
        // 13sp, not 18: the shelf ramp is dense now (a 28sp hero, a 13sp card title, an 11sp caption), and bodyMedium is
        // the card-metadata and synopsis step. The floor is 11sp, which is what still reads across a room.
        assertEquals(13.sp, tvBody)
    }

    private fun assertDescending(chain: List<Pair<String, TextUnit>>, strict: Boolean = false) {
        chain.zipWithNext().forEach { (big, small) ->
            val ok = if (strict) big.second > small.second else big.second >= small.second
            assertTrue("${big.first} (${big.second}) must not be smaller than ${small.first} (${small.second})", ok)
        }
    }

    /**
     * Role names carry an order and screens rely on it: a page headline must never be smaller than an item title drawn
     * inside the page. Each family runs large to small in its declared order, and the headline roles sit strictly
     * between displaySmall and titleLarge. (Body and label are separate families: bodySmall 11 is below labelLarge 14
     * by design, so there is no single ramp from displaySmall to labelSmall.)
     */
    @Test fun `the TV ramp is ordered by role name`() {
        val t = TvTypography
        assertDescending(listOf(
            "displaySmall" to t.displaySmall.fontSize,
            "headlineLarge" to t.headlineLarge.fontSize,
            "headlineMedium" to t.headlineMedium.fontSize,
            "headlineSmall" to t.headlineSmall.fontSize,
            "titleLarge" to t.titleLarge.fontSize,
            "titleMedium" to t.titleMedium.fontSize,
            "titleSmall" to t.titleSmall.fontSize,
        ))
        assertDescending(listOf(
            "headlineLarge" to t.headlineLarge.fontSize,
            "headlineMedium" to t.headlineMedium.fontSize,
            "headlineSmall" to t.headlineSmall.fontSize,
            "titleLarge" to t.titleLarge.fontSize,
        ), strict = true)
        assertDescending(listOf("bodyLarge" to t.bodyLarge.fontSize, "bodyMedium" to t.bodyMedium.fontSize, "bodySmall" to t.bodySmall.fontSize))
        assertDescending(listOf("labelLarge" to t.labelLarge.fontSize, "labelMedium" to t.labelMedium.fontSize, "labelSmall" to t.labelSmall.fontSize))
        assertTrue("the floor is 11sp", t.labelSmall.fontSize >= 11.sp && t.bodySmall.fontSize >= 11.sp)
    }

    @Test fun `every hero title is one token at 28sp`() {
        assertEquals(28.sp, heroTitle.fontSize)
        assertEquals(34.sp, heroTitle.lineHeight)
        assertEquals(FontWeight.SemiBold, heroTitle.fontWeight)
        assertEquals("a hero is the largest headline", TvTypography.headlineLarge.fontSize, heroTitle.fontSize)
    }
}
