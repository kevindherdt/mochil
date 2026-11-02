package net.kdhmedia.bobobooks.ui

import net.kdhmedia.bobobooks.catalogue.PublicationGrouping
import net.kdhmedia.bobobooks.audio.MusicGrouping
import net.kdhmedia.bobobooks.podcast.PodcastEpisodeSort
import net.kdhmedia.bobobooks.podcast.PodcastPlayedFilter
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TvBrowseTabsTest {
    @Test
    fun fewPlainViewsAreTabsButLongSortAndFilterListsStayInTheMenu() {
        assertTrue(tvModesFitAsTabs(tvBrowseModes("books", PublicationGrouping.Series, MusicGrouping.Albums, atRoot = true)))
        assertTrue(tvModesFitAsTabs(tvBrowseModes("music", PublicationGrouping.Series, MusicGrouping.Albums, atRoot = true)))
        assertFalse(tvModesFitAsTabs(tvPodcastEpisodeModes(PodcastEpisodeSort.entries.first(), PodcastPlayedFilter.entries.first())))
        assertFalse(tvModesFitAsTabs(tvSeasonModes(listOf(1, 2), 1)))
    }
}
