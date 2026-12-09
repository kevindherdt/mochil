package net.kdhmedia.mochil.video

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class VideoPlaybackQueueTest {
    @Test fun `each entry's headers stay on the origin they were resolved for`() {
        val debrid = VideoPlaybackEntry(
            libraryId = "jellyfin:abc:v1",
            itemId = "m1",
            title = "Blade Runner",
            url = "https://debrid.example/stream/abc",
            fallbackUrl = "",
            positionMs = 0,
            durationSeconds = 7080.0,
            subtitles = "",
            authorization = mapOf("X-Api-Key" to "debrid-key"),
        )
        val server = debrid.copy(
            itemId = "m2",
            url = "https://jelly.example/Videos/m2/stream?static=true",
            authorization = mapOf("X-Emby-Authorization" to "Emby Token=\"token-1\""),
        )

        val scoped = videoPlaybackHeadersByOrigin(listOf(debrid, server))

        assertEquals(setOf("https://debrid.example:443", "https://jelly.example:443"), scoped.keys)
        assertEquals(mapOf("X-Api-Key" to "debrid-key"), scoped["https://debrid.example:443"])
        assertEquals(
            mapOf("X-Emby-Authorization" to "Emby Token=\"token-1\""),
            scoped["https://jelly.example:443"],
        )
    }

    @Test fun `episode queue keeps bounded neighbors and current index`() {
        val items = (1..80).map(::episode)
        val (window, index) = videoPlaybackWindow(items, items[39], maximumEntries = 20)
        assertEquals(20, window.size)
        assertEquals(items[39].id, window[index].id)
        assertEquals(items[34].id, window.first().id)
    }

    @Test fun `replaying a finished episode starts it instead of advancing to the next`() {
        val fourth = VideoPlaybackEntry("anime", "episode-4", "Episode 4", "url-4", "", 1_421_097, 1421.097, "", finished = true)
        val fifth = fourth.copy(itemId = "episode-5", url = "url-5", positionMs = 13_618, finished = false)
        val queue = VideoPlaybackQueue(listOf(fourth, fifth), 0)
        assertEquals(0L, queue.startPositionMs())
        assertEquals(1_421_097L, queue.entries[0].positionMs) // preserve the server progress snapshot
        assertEquals(13_618L, queue.copy(currentIndex = 1).startPositionMs())
    }

    @Test fun `movies do not unexpectedly autoplay the catalogue`() {
        val movie = episode(1).copy(show = "")
        val (window, index) = videoPlaybackWindow(listOf(movie, episode(2).copy(show = "")), movie)
        assertEquals(listOf(movie), window)
        assertEquals(0, index)
    }

    @Test fun `queue codec rejects oversized payloads`() {
        val entry = VideoPlaybackEntry("library", "item", "Episode", "https://example.test/video", "", 12, 30.0, "", "revision-2")
        val encoded = encodeVideoPlaybackQueue(VideoPlaybackQueue(listOf(entry), 0))
        assertEquals(entry, decodeVideoPlaybackQueue(encoded)?.entries?.single())
        assertNull(decodeVideoPlaybackQueue("x".repeat(1025), maximumBytes = 1024))
    }

    @Test fun `preview positions are bounded and quantized`() {
        assertEquals(0, quantizedVideoPreviewSeconds(0, 100.0))
        assertEquals(20, quantizedVideoPreviewSeconds(27_900, 100.0))
        assertEquals(90, quantizedVideoPreviewSeconds(120_000, 100.0))
        assertNull(quantizedVideoPreviewSeconds(2_000, 0.0))
    }

    @Test fun `preview path retains identity and revision`() {
        val entry = VideoPlaybackEntry("TV Series", "folder/episode 1", "Episode", "url", "", 0, 100.0, "", "rev 2")
        assertEquals("/api/android/v1/video-previews/TV%20Series/folder%2Fepisode%201/20.jpg?v=rev%202", videoPreviewPath(entry, 20))
    }

    @Test fun `versions a server listed survive the queue codec`() {
        val versions = listOf(
            net.kdhmedia.mochil.video.source.VideoPlaybackVersion("ms-1", "1080p", 1080, 8_000_000_000),
            net.kdhmedia.mochil.video.source.VideoPlaybackVersion("ms-2", "720p", 720),
        )
        val entry = VideoPlaybackEntry("library", "item", "Film", "https://cdn.example/a", "", 0, 0.0, "")
            .copy(versions = encodeVideoPlaybackVersions(versions))
        val decoded = decodeVideoPlaybackQueue(encodeVideoPlaybackQueue(VideoPlaybackQueue(listOf(entry), 0)))
        assertEquals(versions, decodeVideoPlaybackVersions(decoded!!.entries.single().versions))
        assertEquals("", encodeVideoPlaybackVersions(emptyList()))
        assertEquals(emptyList<net.kdhmedia.mochil.video.source.VideoPlaybackVersion>(), decodeVideoPlaybackVersions(""))
    }

    @Test fun `a source that must be asked about a title is asked once, for that title`() {
        val asked = mutableListOf<String>()
        val source = object : net.kdhmedia.mochil.video.source.VideoSource {
            override val key = "asked"
            override val requiresPlaybackPreparation = true
            override val artworkAuthorization: String? get() = error("not used by this test")
            override fun streamUrl(item: VideoItem, quality: net.kdhmedia.mochil.playback.PlaybackQuality) = error("not used by this test")
            override fun fallbackUrl(item: VideoItem, quality: net.kdhmedia.mochil.playback.PlaybackQuality) = error("not used by this test")
            override fun preparePlayback(
                item: VideoItem,
                quality: net.kdhmedia.mochil.playback.PlaybackQuality,
                version: String?,
            ): net.kdhmedia.mochil.video.source.VideoPlaybackPreparation {
                asked += item.id
                return net.kdhmedia.mochil.video.source.VideoPlaybackPreparation(
                    url = "https://debrid.example/${item.id}",
                    headers = mapOf("X-Api-Key" to "debrid-key"),
                    versions = listOf(net.kdhmedia.mochil.video.source.VideoPlaybackVersion(item.id, "1080p", 1080)),
                )
            }
            override fun videos(libraryId: String, show: VideoShow?, season: Int?, query: String, offset: Int): VideoPage<VideoItem> = error("not used by this test")
            override fun shows(libraryId: String, query: String, offset: Int): VideoPage<VideoShow> = error("not used by this test")
            override fun details(libraryId: String, show: String?, itemId: String?): VideoTitleDetails = error("not used by this test")
            override fun continueWatching(libraryId: String): List<VideoItem> = error("not used by this test")
            override fun dismissContinueWatching(item: VideoItem) = error("not used by this test")
            override fun setWatched(item: VideoItem, watched: Boolean) = error("not used by this test")
            override fun artworkUrl(path: String) = error("not used by this test")
        }
        val items = (1..6).map(::episode)
        val queue = videoPlaybackQueue(items, items[2], source, net.kdhmedia.mochil.playback.PlaybackQuality.Maximum)

        assertEquals("only the title being played is resolved before the first frame", listOf("id-3"), asked)
        assertEquals(1, queue.entries.size)
        assertEquals(0, queue.currentIndex)
        assertEquals(mapOf("X-Api-Key" to "debrid-key"), queue.entries.single().authorization)
    }

    private fun episode(number: Int) = VideoItem("id-$number", "library", "Episode $number", "Show", 1, number, 1200.0, "", "/video/$number", "", 0.0, emptyList())
}
