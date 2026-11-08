package net.kdhmedia.bobobooks.video

import android.app.Activity
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.StateListDrawable
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.widget.TextView
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class VideoOverlayFocusTest {
    @Test
    fun `tv video menu actions visibly indicate remote focus`() {
        val activity = Robolectric.buildActivity(Activity::class.java).setup().get()
        val overlay = VideoPlayerOverlay(activity, {}, {}, {}, {}, {}, television = true)
        activity.setContentView(overlay)
        overlay.setTrackAvailability(audio = true, subtitles = true)
        overlay.setControlsVisible(true)
        fun find(view: View, description: String): View? {
            if (view.contentDescription == description) return view
            if (view is ViewGroup) for (index in 0 until view.childCount) {
                find(view.getChildAt(index), description)?.let { return it }
            }
            return null
        }
        find(overlay, "More video options")!!.performClick()
        val action = find(overlay, "Audio track") as TextView
        assertTrue("TV menu action needs a focus-aware background", action.background is StateListDrawable)
        val background = action.background as StateListDrawable
        background.state = intArrayOf()
        val unfocused = (background.current as GradientDrawable).color!!.defaultColor
        background.state = intArrayOf(android.R.attr.state_focused)
        val focused = (background.current as GradientDrawable).color!!.defaultColor
        assertNotEquals("Focused action must be visually distinct", unfocused, focused)
    }

    @Test
    fun `all available tv menu actions show focus and activate with remote or keyboard`() {
        val activity = Robolectric.buildActivity(Activity::class.java).setup().get()
        val activated = mutableListOf<String>()
        val overlay = VideoPlayerOverlay(
            activity, { activated.add("Close video") }, {},
            { activated.add("Audio track") }, { activated.add("Subtitle track") }, {}, television = true,
        )
        activity.setContentView(overlay)
        overlay.setTrackAvailability(audio = true, subtitles = true)
        overlay.setControlsVisible(true)

        fun find(view: View, description: String): View? {
            if (view.contentDescription == description && (description != "Close video" || view is TextView)) return view
            if (view is ViewGroup) for (index in 0 until view.childCount) {
                find(view.getChildAt(index), description)?.let { return it }
            }
            return null
        }
        val more = find(overlay, "More video options")!!
        for ((label, key) in listOf(
            "Audio track" to KeyEvent.KEYCODE_DPAD_CENTER,
            "Subtitle track" to KeyEvent.KEYCODE_ENTER,
            "Close video" to KeyEvent.KEYCODE_DPAD_CENTER,
        )) {
            more.performClick()
            val action = find(overlay, label)!!
            assertTrue("$label must take focus", action.requestFocus())
            assertTrue("$label must be focused", action.isFocused)
            val background = action.background as StateListDrawable
            val focused = (background.current as GradientDrawable).color!!.defaultColor
            action.clearFocus()
            val unfocused = (background.current as GradientDrawable).color!!.defaultColor
            assertNotEquals("$label needs visible focus", unfocused, focused)
            assertTrue(action.requestFocus())
            action.dispatchKeyEvent(KeyEvent(KeyEvent.ACTION_DOWN, key))
            action.dispatchKeyEvent(KeyEvent(KeyEvent.ACTION_UP, key))
            assertTrue("$label callback must run", activated.lastOrNull() == label)
            assertTrue("menu must close after $label", (action.parent as View).visibility == View.GONE)
        }
    }
}
