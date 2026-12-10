package net.kdhmedia.mochil.video

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The remembered copy is one line of the chooser's behaviour that is easy to get subtly wrong: it has to survive the
 * chooser closing, preselect the same row next time, and disappear when the server stops listing it — otherwise the
 * list keeps offering a link that cannot play.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class VideoVersionChoicesTest {
    private val context: Context get() = ApplicationProvider.getApplicationContext()

    private fun versions(vararg ids: String) = ids.map { VideoPlaybackVersion(id = it, label = it) }

    @Test
    fun `a chosen copy is remembered for its item and its library`() {
        val choices = VideoVersionChoices(context)
        choices.remember("movies", "m1", "ms-2")

        assertEquals("ms-2", choices.remembered("movies", "m1"))
        assertEquals("the same item id in another library is a different title", null, choices.remembered("shows", "m1"))
    }

    @Test
    fun `a remembered copy the server still lists is preselected`() {
        val choices = VideoVersionChoices(context)
        choices.remember("movies", "m1", "ms-2")

        assertEquals("ms-2", choices.prune("movies", "m1", versions("ms-1", "ms-2")))
    }

    @Test
    fun `a remembered copy the server no longer lists is forgotten`() {
        val choices = VideoVersionChoices(context)
        choices.remember("movies", "m1", "ms-9")

        assertNull("a link that went away is not preselected", choices.prune("movies", "m1", versions("ms-1", "ms-2")))
        assertNull("and the entry is dropped, not left behind", choices.remembered("movies", "m1"))
    }

    @Test
    fun `a remembered notice row is never preselected`() {
        val choices = VideoVersionChoices(context)
        choices.remember("movies", "m1", "m1")
        val notice = VideoPlaybackVersion(id = "m1", label = "No compatible stream", notice = "No compatible stream")

        assertNull(choices.prune("movies", "m1", listOf(notice)))
    }
}
