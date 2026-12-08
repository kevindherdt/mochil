package net.kdhmedia.mochil.video.source

import net.kdhmedia.mochil.auth.DeviceCredential
import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.video.VideoClient
import net.kdhmedia.mochil.video.VideoItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/**
 * The seam's first implementation must be the old behaviour exactly: same paths, same rewriting, same silence when
 * there is nothing to show. These assertions pin the strings `VideoClient` produced before the seam existed.
 */
class MochilVideoSourceTest {
    private val credential = DeviceCredential("https://cloud.example", "device-1", "tok")
    private val source = MochilVideoSource(credential)

    private fun item(stream: String = "", hls: String = "") = VideoItem(
        id = "1", libraryId = "movies", title = "Film", show = "", season = 0, episode = 0, durationSeconds = 600.0,
        artworkPath = "", streamPath = stream, hlsPath = hls, resumeSeconds = 0.0, subtitles = emptyList(),
    )

    @Test
    fun `artwork paths get the server address and the android artwork route`() {
        assertEquals("https://cloud.example/api/android/v1/video-artwork/poster.jpg?client_artwork=2", source.artworkUrl("/api/video-artwork/poster.jpg"))
        assertEquals("https://cloud.example/api/android/v1/video-metadata-artwork/poster.jpg", source.artworkUrl("/api/video-metadata-artwork/poster.jpg"))
        assertEquals("https://cloud.example/already/absolute.jpg", source.artworkUrl("/already/absolute.jpg"))
        assertEquals("", source.artworkUrl(""))
        assertEquals("Bearer tok", source.artworkAuthorization)
    }

    @Test
    fun `the stream is the file at maximum and the hls variant below it`() {
        val both = item(stream = "/videos/1/file.mkv", hls = "/api/video-hls/1/index.m3u8")
        assertEquals("https://cloud.example/api/android/v1/video-stream/1/file.mkv", source.streamUrl(both, PlaybackQuality.Maximum))
        assertEquals("https://cloud.example/api/android/v1/video-hls/1/high/index.m3u8", source.streamUrl(both, PlaybackQuality.High))
        assertEquals("https://cloud.example/api/android/v1/video-hls/1/low/index.m3u8", source.streamUrl(both, PlaybackQuality.Low))
    }

    @Test
    fun `a file with only an hls path still plays at maximum`() {
        val hlsOnly = item(hls = "/api/video-hls/1/index.m3u8")
        assertEquals("https://cloud.example/api/android/v1/video-hls/1/index.m3u8", source.streamUrl(hlsOnly, PlaybackQuality.Maximum))
        assertEquals("", source.streamUrl(item(), PlaybackQuality.Maximum))
    }

    @Test
    fun `the fallback exists only when a maximum playback has a second path to try`() {
        assertEquals(
            "https://cloud.example/api/android/v1/video-hls/1/index.m3u8",
            source.fallbackUrl(item(stream = "/videos/1/file.mkv", hls = "/api/video-hls/1/index.m3u8"), PlaybackQuality.Maximum),
        )
        assertEquals("", source.fallbackUrl(item(stream = "/videos/1/file.mkv"), PlaybackQuality.Maximum))
        assertEquals(
            "",
            source.fallbackUrl(item(stream = "/videos/1/file.mkv", hls = "/api/video-hls/1/index.m3u8"), PlaybackQuality.High),
        )
    }

    @Test
    fun `subtitle paths keep the server's android route`() {
        assertEquals(
            "/api/android/v1/video-subtitles/movies/1/2.vtt",
            VideoClient().subtitlePath("movies", "1", 2),
        )
    }

    @Test
    fun `continue watching is this library's unfinished, undismissed, playable videos`() {
        val playing = item(stream = "/videos/1/file.mkv").copy(id = "a", resumeSeconds = 60.0)
        val wrongLibrary = playing.copy(id = "b", libraryId = "tv")
        val dismissed = playing.copy(id = "c", dismissed = true)
        val nearlyDone = playing.copy(id = "d", resumeSeconds = 590.0)
        val unplayable = playing.copy(id = "e", streamPath = "", hlsPath = "")
        val notStarted = playing.copy(id = "f", resumeSeconds = 0.0)

        val found = videoContinueWatchingFor(listOf(playing, wrongLibrary, dismissed, nearlyDone, unplayable, notStarted), "movies")

        assertEquals(listOf("a"), found.map { it.id })
    }

    @Test
    fun `continue watching stops at twelve`() {
        val items = (1..20).map { item(stream = "/videos/1/file.mkv").copy(id = "$it", resumeSeconds = 30.0) }
        assertEquals(12, videoContinueWatchingFor(items, "movies").size)
    }

    @Test
    fun `a missing credential is a null source, not a crash`() {
        assertNull(VideoSourceRegistry({ null }).sourceFor("movies"))
    }
}
