package net.kdhmedia.mochil.video.source

import org.junit.Assert.assertEquals
import org.junit.Test

class VideoSourceKeysTest {
    @Test
    fun `a mochil library id belongs to the mochil source`() {
        assertEquals("mochil", videoSourceKeyFor("movies"))
        assertEquals("mochil", videoSourceKeyFor(""))
        assertEquals("mochil", videoSourceKeyFor("my-jellyfin-shelf"))
    }

    @Test
    fun `a jellyfin library id carries its connection`() {
        assertEquals("jellyfin:abc123", videoSourceKeyFor("jellyfin:abc123:view-movies"))
    }

    @Test
    fun `a malformed jellyfin id falls back to mochil`() {
        assertEquals("mochil", videoSourceKeyFor("jellyfin:"))
        assertEquals("mochil", videoSourceKeyFor("jellyfin::view"))
        assertEquals("mochil", videoSourceKeyFor("jellyfin"))
        assertEquals("mochil", videoSourceKeyFor("jellyfin:abc123:"))
    }
}
