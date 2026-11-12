package net.kdhmedia.bobobooks.video

import net.kdhmedia.bobobooks.auth.DeviceCredential
import org.junit.Assert.assertEquals
import org.junit.Test

class VideoEmptyArtworkTest {
    @Test fun blankArtworkDoesNotResolveToServerRoot() {
        val credential = DeviceCredential("https://example.test", "device", "token")
        assertEquals("", VideoClient().absolute(credential, ""))
        assertEquals("", VideoClient().absolute(credential, "  "))
    }
}
