package net.kdhmedia.mochil.ui

import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * A Jellyfin catalog title the server knows only by id has no backdrop, so the hero's backdrop URL answers 404 and the
 * screen drew the bare gradient. The layer falls back to the title's poster once the backdrop has failed.
 */
class TvBackdropFallbackTest {
    private val backdrop = "https://h/Items/1/Images/Backdrop/0?maxWidth=1920"
    private val poster = "https://h/Items/1/Images/Primary?maxWidth=480"
    private val art = TvBackdropArt(backdrop, fallback = poster)

    @Test fun `the backdrop is drawn until it fails`() {
        assertEquals(backdrop, tvBackdropShown(art, failedUrl = ""))
    }

    @Test fun `the poster is drawn once the backdrop has failed`() {
        assertEquals(poster, tvBackdropShown(art, failedUrl = backdrop))
    }

    @Test fun `a failure of some earlier screen's art changes nothing`() {
        assertEquals(backdrop, tvBackdropShown(art, failedUrl = "https://h/Items/2/Images/Backdrop/0"))
    }

    @Test fun `with no fallback, or the fallback being the art itself, the failed art stays`() {
        assertEquals(backdrop, tvBackdropShown(TvBackdropArt(backdrop), failedUrl = backdrop))
        assertEquals(poster, tvBackdropShown(TvBackdropArt(poster, fallback = poster), failedUrl = poster))
    }

    @Test fun `no art is no art`() {
        assertEquals("", tvBackdropShown(TvBackdropArt(), failedUrl = ""))
    }
}
