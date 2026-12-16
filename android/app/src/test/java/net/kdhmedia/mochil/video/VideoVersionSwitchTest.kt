package net.kdhmedia.mochil.video

import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class VideoVersionSwitchTest {
    private val dub = VideoPlaybackVersion(
        id = "ms-dub",
        label = "1080p · Russian dub",
        height = 1080,
        sizeBytes = 2_000_000_000,
        details = listOf("1080p · WEB-DL", "DDP 5.1 · Russian", "1.9 GB"),
        url = "https://debrid.example/dub",
        headers = mapOf("X-Api-Key" to "dub-key"),
    )
    private val notice = VideoPlaybackVersion(
        id = "",
        label = "No compatible stream",
        notice = "No streams were found for this title.",
    )
    private val subs = VideoPlaybackVersion(
        id = "ms-subs",
        label = "1080p · Multi subs",
        height = 1080,
        sizeBytes = 1_400_000_000,
        details = listOf("1080p · BluRay", "AAC 2.0 · Japanese", "1.3 GB"),
        url = "https://debrid.example/subs",
        headers = mapOf("X-Api-Key" to "subs-key"),
    )
    private val entry = VideoPlaybackEntry(
        libraryId = "jellyfin:abc:v1",
        itemId = "m1",
        title = "Blade Runner",
        url = "https://debrid.example/first",
        fallbackUrl = "",
        positionMs = 1_000,
        durationSeconds = 7_080.0,
        subtitles = "",
        authorization = mapOf("X-Api-Key" to "first-key"),
        versions = encodeVideoPlaybackVersions(listOf(dub, notice, subs)),
    )
    private val next = entry.copy(itemId = "m2", title = "Blade Runner 2049", url = "https://debrid.example/next", versions = "")

    @Test fun `rows reach the player without another round trip, in the server's order`() {
        val rows = videoEntryVersions(entry)

        assertEquals(listOf("ms-dub", "", "ms-subs"), rows.map { it.id })
        assertEquals(listOf("1080p · Russian dub", "No compatible stream", "1080p · Multi subs"), rows.map { it.label })
        assertEquals(listOf("1080p · WEB-DL", "DDP 5.1 · Russian", "1.9 GB"), rows[0].details)
        assertEquals("No streams were found for this title.", rows[1].notice)
    }

    @Test fun `a notice is a sentence and never a choice`() {
        val choices = videoPlayableVersions(entry)

        assertEquals(listOf("ms-dub", "ms-subs"), choices.map { it.id })
        assertTrue(choices.none { it.notice.isNotBlank() })
    }

    @Test fun `switching plays the chosen copy from where the person was`() {
        val queue = videoVersionSwitch(listOf(entry, next), 0, "ms-subs", 62_400)!!

        assertEquals(0, queue.currentIndex)
        assertEquals(62_400L, queue.startPositionMs())
        assertEquals("https://debrid.example/subs", queue.entries[0].url)
        assertEquals(mapOf("X-Api-Key" to "subs-key"), queue.entries[0].authorization)
        // The rest of the queue keeps its own resolved link, and the chooser keeps offering every copy after the switch.
        assertEquals("https://debrid.example/next", queue.entries[1].url)
        assertEquals(listOf("ms-dub", "ms-subs"), videoPlayableVersions(queue.entries[0]).map { it.id })
    }

    @Test fun `switching carries the chosen copy's fallback headers`() {
        val emby = mapOf("X-Emby-Authorization" to "MediaBrowser Token=\"token-1\"")
        val withFallback = subs.copy(
            fallbackUrl = "https://jelly.example/Videos/m1/stream",
            fallbackHeaders = emby,
        )
        val versions = encodeVideoPlaybackVersions(listOf(withFallback))
        val queue = videoVersionSwitch(listOf(entry.copy(versions = versions)), 0, "ms-subs", 0)!!

        assertEquals("https://jelly.example/Videos/m1/stream", queue.entries[0].fallbackUrl)
        assertEquals(emby, queue.entries[0].fallbackAuthorization)
    }

    @Test fun `a copy the server no longer lists is not switchable`() {
        assertNull(videoVersionSwitch(listOf(entry), 0, "ms-gone", 0))
        assertNull(videoVersionSwitch(listOf(entry), 0, "", 0))
        assertNull(videoVersionSwitch(listOf(entry), 4, "ms-dub", 0))
    }

    @Test fun `a title the server answered with a notice offers nothing to switch to`() {
        val only = entry.copy(versions = encodeVideoPlaybackVersions(listOf(notice)))

        assertEquals(0, videoPlayableVersions(only).size)
        assertNull(videoVersionSwitch(listOf(only), 0, "ms-dub", 0))
    }
}
