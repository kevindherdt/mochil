package net.kdhmedia.mochil.video

import org.junit.Assert.assertEquals
import org.junit.Test

/** The remote's path down a version list: notice rows are stepped over, and the ranking does not wrap. */
class VideoVersionRowCursorTest {
    @Test
    fun `steps over a notice row`() {
        assertEquals(2, movedVersionRow(listOf(true, false, true), current = 0, step = 1))
    }

    @Test
    fun `stops at the last playable row instead of wrapping`() {
        assertEquals(-1, movedVersionRow(listOf(true, true), current = 1, step = 1))
    }

    @Test
    fun `stops at the first row instead of wrapping`() {
        assertEquals(-1, movedVersionRow(listOf(true, true), current = 0, step = -1))
    }

    @Test
    fun `a tail of notice rows is not entered`() {
        assertEquals(-1, movedVersionRow(listOf(true, false, false), current = 0, step = 1))
    }

    @Test
    fun `a list with nothing playable goes nowhere`() {
        assertEquals(-1, movedVersionRow(listOf(false, false), current = 0, step = 1))
        assertEquals(-1, movedVersionRow(emptyList(), current = 0, step = 1))
    }

    @Test
    fun `a stale index recovers to the neighbouring playable row`() {
        assertEquals(0, movedVersionRow(listOf(true, true, true), current = -1, step = 1))
        assertEquals(2, movedVersionRow(listOf(true, true, true), current = 3, step = -1))
    }
}
