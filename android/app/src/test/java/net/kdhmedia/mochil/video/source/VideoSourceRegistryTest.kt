package net.kdhmedia.mochil.video.source

import net.kdhmedia.mochil.auth.DeviceCredential
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class VideoSourceRegistryTest {
    private val credential = DeviceCredential("https://cloud.example", "device-1", "tok")

    @Test
    fun `a server library answers once and is reused`() {
        val registry = VideoSourceRegistry({ credential })
        val first = registry.sourceFor("movies")
        assertTrue(first is MochilVideoSource)
        assertSame(first, registry.sourceFor("tv"))
    }

    @Test
    fun `a new credential replaces the source rather than reusing the old token`() {
        var saved: DeviceCredential? = credential
        val registry = VideoSourceRegistry({ saved })
        val first = registry.sourceFor("movies")
        saved = DeviceCredential("https://other.example", "device-2", "tok2")
        val second = registry.sourceFor("movies")
        assertNotSame(first, second)
        assertEquals("tok2", (second as MochilVideoSource).saved.token)
    }

    @Test
    fun `no credential is no source`() {
        assertNull(VideoSourceRegistry({ null }).sourceFor("movies"))
    }

    @Test
    fun `a jellyfin library goes to the adapter registered for its connection`() {
        val keys = mutableListOf<String>()
        val registry = VideoSourceRegistry({ credential }, otherSource = { keys += it; null })
        assertNull(registry.sourceFor("jellyfin:abc123:view-movies"))
        assertEquals(listOf("jellyfin:abc123"), keys)
    }
}
