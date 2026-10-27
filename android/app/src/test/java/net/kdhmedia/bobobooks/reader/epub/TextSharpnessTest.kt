package net.kdhmedia.bobobooks.reader.epub

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TextSharpnessTest {
    @Test fun stepsThroughTheStrengthsAndBackToOff() {
        assertEquals(listOf(TextSharpness.Light, TextSharpness.Medium, TextSharpness.Strong, TextSharpness.Off), generateSequence(TextSharpness.Off) { it.next() }.drop(1).take(4).toList())
    }

    @Test fun offLeavesTheThemeColoursAlone() {
        assertNull(sharpTextColors(TextSharpness.Off, dark = false, sepia = false))
        assertNull(sharpTextColors(TextSharpness.Off, dark = true, sepia = false))
    }

    @Test fun sharpTextIsPureBlackOnWhiteAndWhiteOnBlack() {
        assertEquals(0xFF000000.toInt() to 0xFFFFFFFF.toInt(), sharpTextColors(TextSharpness.Medium, dark = false, sepia = false))
        assertEquals(0xFFFFFFFF.toInt() to 0xFF000000.toInt(), sharpTextColors(TextSharpness.Medium, dark = true, sepia = false))
    }

    @Test fun sepiaKeepsItsOwnColours() = assertNull(sharpTextColors(TextSharpness.Strong, dark = false, sepia = true))

    @Test fun theStyleCarriesTheStrokeAndOffRemovesIt() {
        assertTrue(sharpTextScript(TextSharpness.Light).contains("-webkit-text-stroke:0.12px"))
        assertTrue(sharpTextScript(TextSharpness.Strong).contains("-webkit-text-stroke:0.3px"))
        assertFalse(sharpTextScript(TextSharpness.Off).contains("text-stroke"))
        assertTrue(sharpTextScript(TextSharpness.Off).contains("s.textContent=''"))
    }
}
