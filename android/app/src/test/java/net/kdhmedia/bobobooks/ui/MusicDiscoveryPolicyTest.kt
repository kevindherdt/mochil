package net.kdhmedia.bobobooks.ui

import net.kdhmedia.bobobooks.audio.MusicGrouping
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class MusicDiscoveryPolicyTest {
    @Test fun discoveryRemainsBoundedAndAddressable() {
        assertEquals(5, DISCOVERY_VISIBLE_TRACKS)
        assertEquals("Discover", musicGroupingLabel(MusicGrouping.Discover, "music"))
        assertTrue(DISCOVERY_VISIBLE_TRACKS < 10)
    }
}
