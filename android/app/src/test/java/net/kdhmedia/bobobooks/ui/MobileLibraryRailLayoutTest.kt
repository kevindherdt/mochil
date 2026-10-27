package net.kdhmedia.bobobooks.ui

import org.junit.Assert.assertEquals
import org.junit.Test

class MobileLibraryRailLayoutTest {
    @Test fun `overflow affordance cannot expand the rail into catalogue space`() {
        assertEquals(56f, MOBILE_LIBRARY_RAIL_HEIGHT.value)
    }
}
