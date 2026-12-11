package net.kdhmedia.mochil.ui

import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import org.junit.Assert.assertEquals
import org.junit.Test

class VideoVersionViewTest {
    private fun copy(id: String, height: Int, gb: Long, cached: Boolean? = true) = VideoPlaybackVersion(
        id = id, label = id, height = height, sizeBytes = gb * 1_073_741_824L, cached = cached, url = "https://x/$id",
    )

    private val notice = VideoPlaybackVersion(id = "", label = "Nothing found", notice = "Nothing found")

    private val list = listOf(
        copy("a1080", 1080, 8),
        copy("b2160-uncached", 2160, 90, cached = false),
        copy("c2160", 2160, 60),
        copy("d720", 720, 3, cached = null),
        copy("e1080-big", 1080, 20),
    )

    private fun ids(view: VersionView, versions: List<VideoPlaybackVersion> = list) =
        arrangeVersions(versions, view).rows.map { it.id }

    @Test fun tiersFollowTheLines() {
        assertEquals(VersionTier.Uhd, versionTier(copy("x", 2160, 1)))
        assertEquals(VersionTier.Uhd, versionTier(copy("x", 1600, 1).copy(details = listOf("4K"))))
        assertEquals(VersionTier.FullHd, versionTier(copy("x", 1080, 1)))
        assertEquals(VersionTier.Hd, versionTier(copy("x", 720, 1)))
        assertEquals(VersionTier.Other, versionTier(copy("x", 480, 1)))
        assertEquals(VersionTier.Other, versionTier(copy("x", 0, 1)))
    }

    @Test fun bestKeepsServerOrderAndLiftsReadyCopies() {
        val view = VersionView(cachedOnly = false)
        // 4K, then 1080p, then 720p; inside a size cached first, unknown next, uncached last, server order otherwise.
        assertEquals(listOf("c2160", "b2160-uncached", "a1080", "e1080-big", "d720"), ids(view))
    }

    @Test fun readyOnlyDropsUncachedButKeepsUnknown() {
        val arranged = arrangeVersions(list, VersionView(cachedOnly = true))
        assertEquals(listOf("c2160", "a1080", "e1080-big", "d720"), arranged.rows.map { it.id })
        assertEquals(1, arranged.hiddenUncached)
        assertEquals(5, arranged.total)
    }

    @Test fun readyOnlyNeverEmptiesATitleThatHasCopies() {
        val onlyUncached = listOf(copy("u", 1080, 5, cached = false))
        assertEquals(listOf("u"), ids(VersionView(cachedOnly = true), onlyUncached))
    }

    @Test fun resolutionOrderIsHighestFirstThenSize() {
        assertEquals(
            listOf("c2160", "e1080-big", "a1080", "d720"),
            ids(VersionView(order = VersionOrder.Resolution)),
        )
    }

    @Test fun sizeOrderIsLargestFirst() {
        assertEquals(listOf("c2160", "e1080-big", "a1080", "d720"), ids(VersionView(order = VersionOrder.Size)))
    }

    @Test fun tierOnlyShowsThatTier() {
        assertEquals(listOf("a1080", "e1080-big"), ids(VersionView(tier = VersionTier.FullHd)))
        assertEquals(listOf("c2160"), ids(VersionView(tier = VersionTier.Uhd)))
    }

    @Test fun eachTierIsCappedAtTwentyFiveWhenNoTierIsChosen() {
        val many = (1..40).map { copy("u$it", 2160, it.toLong()) } + (1..40).map { copy("f$it", 1080, it.toLong()) }
        val rows = arrangeVersions(many, VersionView()).rows
        assertEquals(25, rows.count { it.id.startsWith("u") })
        assertEquals(25, rows.count { it.id.startsWith("f") })
        // Choosing a tier lifts the cap to every copy of it.
        assertEquals(40, arrangeVersions(many, VersionView(tier = VersionTier.Uhd)).rows.size)
    }

    @Test fun noticeRowsSurviveAndGoLast() {
        val arranged = arrangeVersions(listOf(notice, copy("a", 1080, 1)), VersionView(tier = VersionTier.Uhd))
        assertEquals(listOf(""), arranged.rows.map { it.id })
        assertEquals(0, arranged.shown)
    }

    @Test fun sizeOrderStillKeepsTheSizesInTheirOwnGroups() {
        val mixed = listOf(copy("hd", 720, 50), copy("full", 1080, 40), copy("uhd", 2160, 1), copy("sd", 480, 90))
        assertEquals(listOf("uhd", "full", "hd", "sd"), ids(VersionView(order = VersionOrder.Size), mixed))
        assertEquals(listOf("uhd", "full", "hd", "sd"), ids(VersionView(order = VersionOrder.Resolution), mixed))
    }

    @Test fun theCapIsConfigurableAndSaysWhatItLeftOut() {
        val many = (1..40).map { copy("u$it", 2160, it.toLong()) } + (1..30).map { copy("f$it", 1080, it.toLong()) }
        val arranged = arrangeVersions(many, VersionView(perTier = 10))
        assertEquals(20, arranged.rows.size)
        assertEquals(List(10) { "u${it + 1}" } + List(10) { "f${it + 1}" }, arranged.rows.map { it.id })
        assertEquals("4K 10 of 40 · 1080p 10 of 30", arranged.capNote)
        assertEquals("", arrangeVersions(many, VersionView(perTier = 100)).capNote)
        assertEquals(25, VersionView().perTier)
        assertEquals(listOf(10, 25, 50, 100), VersionView.PerTierChoices)
    }

    @Test fun aTelevisionKeepsOneFlatListInTheServersOrder() {
        // No size groups: a cached 1080p still leads a cached 4K because the server listed it first.
        val tv = arrangeVersions(list, VersionView.Television).rows.map { it.id }
        assertEquals(listOf("a1080", "c2160", "e1080-big", "d720", "b2160-uncached"), tv)
    }

    @Test fun unknownReadinessIsNeverTreatedAsUncached() {
        val allUnknown = listOf(copy("a", 1080, 5, cached = null), copy("b", 720, 2, cached = null))
        val arranged = arrangeVersions(allUnknown, VersionView(cachedOnly = true))
        assertEquals(listOf("a", "b"), arranged.rows.map { it.id })
        assertEquals(0, arranged.hiddenUncached)
    }

    @Test fun aTitleWithOnlyNoticesReportsTheirSentencesOnce() {
        val arranged = arrangeVersions(listOf(notice, notice.copy(id = "n2")), VersionView())
        assertEquals(0, arranged.shown)
        assertEquals(listOf("Nothing found"), arranged.notices)
    }
}
