package net.kdhmedia.bobobooks.ui

import org.junit.Assert.assertEquals
import org.junit.Test

class TabSwipeTest {
    private val tabs = listOf("discover", "series", "authors", "all")

    @Test
    fun swipingLeftGoesForwardAndRightGoesBack() {
        assertEquals("authors", tabAfterSwipe(tabs, "series", -120f, 72f))
        assertEquals("discover", tabAfterSwipe(tabs, "series", 120f, 72f))
    }

    @Test
    fun shortSwipesAndTheEndsStayPut() {
        assertEquals("series", tabAfterSwipe(tabs, "series", -40f, 72f))
        assertEquals("discover", tabAfterSwipe(tabs, "discover", 200f, 72f))
        assertEquals("all", tabAfterSwipe(tabs, "all", -200f, 72f))
        assertEquals("elsewhere", tabAfterSwipe(tabs, "elsewhere", -200f, 72f))
    }
}
