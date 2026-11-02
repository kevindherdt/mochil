package net.kdhmedia.bobobooks.ui

import net.kdhmedia.bobobooks.video.VideoShow
import org.junit.Assert.assertEquals
import org.junit.Test

class VideoShowSubtitleTest {
    private fun show(year: Int, seasons: List<Int>, count: Int = 12) = VideoShow("Show", "Show", "id", count, seasons, "", year = year)

    @Test
    fun theSubtitleNamesYearAndSeasonsLikeAPosterShelf() {
        assertEquals("2006 · 2 seasons", videoShowSubtitle(show(2006, listOf(1, 2))))
        assertEquals("1 season", videoShowSubtitle(show(0, listOf(1))))
        assertEquals("12 episodes", videoShowSubtitle(show(0, emptyList())))
    }
}
