package net.kdhmedia.bobobooks.video

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.StateListDrawable
import android.view.Gravity
import android.view.View
import android.widget.FrameLayout
import android.widget.ImageButton
import android.widget.LinearLayout
import android.widget.TextView

@android.annotation.SuppressLint("ViewConstructor")
internal class VideoPlayerOverlay(
    context: Context,
    onClose: () -> Unit,
    onRotate: () -> Unit,
    onAudioTracks: () -> Unit,
    onSubtitleTracks: () -> Unit,
    onPictureInPicture: () -> Unit,
) : FrameLayout(context) {
    private var audioAvailable = false
    private var subtitlesAvailable = false
    private val audioAction: TextView = menuAction("Audio track") { onAudioTracks() }
    private val subtitleAction: TextView = menuAction("Subtitle track") { onSubtitleTracks() }
    private val menu: LinearLayout = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.END
        setPadding(dp(6), dp(6), dp(6), dp(6))
        background = roundedBackground(0xE61A1A1E.toInt(), dp(12).toFloat())
        addView(audioAction)
        addView(subtitleAction)
        addView(menuAction("Rotate") { onRotate() })
        addView(menuAction("Picture in picture") { onPictureInPicture() })
        addView(menuAction("Close video") { onClose() })
        visibility = GONE
    }
    private val more = ImageButton(context).apply {
        setImageResource(android.R.drawable.ic_menu_more)
        contentDescription = "More video options"
        setColorFilter(Color.WHITE)
        background = roundedBackground(0x9918181B.toInt(), dp(24).toFloat())
        setOnClickListener { menu.visibility = if (menu.visibility == VISIBLE) GONE else VISIBLE }
        visibility = GONE
    }
    private val message = TextView(context).apply {
        setTextColor(Color.WHITE)
        textSize = 15f
        gravity = Gravity.CENTER
        setPadding(dp(20), dp(12), dp(20), dp(8))
    }
    private val messageAction = TextView(context).apply {
        setTextColor(0xFFFFB18F.toInt())
        textSize = 16f
        gravity = Gravity.CENTER
        isFocusable = true
        background = focusBackground()
        setPadding(dp(20), dp(8), dp(20), dp(12))
        visibility = GONE
    }
    private val messagePanel = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.CENTER
        background = roundedBackground(0xE618181B.toInt(), dp(12).toFloat())
        addView(message, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
        addView(messageAction, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48)))
        visibility = GONE
    }

    init {
        isClickable = false
        addView(more, LayoutParams(dp(48), dp(48), Gravity.TOP or Gravity.END).apply { topMargin = dp(12); marginEnd = dp(12) })
        addView(menu, LayoutParams(dp(210), LayoutParams.WRAP_CONTENT, Gravity.TOP or Gravity.END).apply { topMargin = dp(68); marginEnd = dp(12) })
        addView(messagePanel, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT, Gravity.BOTTOM or Gravity.CENTER_HORIZONTAL).apply { marginStart = dp(24); marginEnd = dp(24); bottomMargin = dp(140) })
        refreshAvailability()
    }

    fun setControlsVisible(visible: Boolean) {
        more.visibility = if (visible) VISIBLE else GONE
        if (!visible) menu.visibility = GONE
    }

    fun setTrackAvailability(audio: Boolean, subtitles: Boolean) {
        audioAvailable = audio
        subtitlesAvailable = subtitles
        refreshAvailability()
    }

    fun showMessage(value: String, actionLabel: String? = null, action: (() -> Unit)? = null) {
        message.text = value
        messageAction.visibility = if (actionLabel != null && action != null) VISIBLE else GONE
        messageAction.text = actionLabel.orEmpty()
        messageAction.contentDescription = actionLabel.orEmpty()
        messageAction.setOnClickListener { action?.invoke() }
        messagePanel.visibility = VISIBLE
        if (messageAction.visibility == VISIBLE) messageAction.requestFocus()
    }

    fun clearMessage() {
        messagePanel.visibility = GONE
        messageAction.setOnClickListener(null)
    }

    private fun refreshAvailability() {
        audioAction.visibility = if (audioAvailable) VISIBLE else GONE
        subtitleAction.visibility = if (subtitlesAvailable) VISIBLE else GONE
    }

    private fun menuAction(label: String, action: () -> Unit): TextView = TextView(context).apply {
        text = label
        contentDescription = label
        setTextColor(Color.WHITE)
        textSize = 16f
        gravity = Gravity.CENTER_VERTICAL
        setPadding(dp(16), dp(12), dp(16), dp(12))
        isFocusable = true
        setOnClickListener { closeMenu(); action() }
        layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(48))
    }

    private fun closeMenu() { menu.visibility = GONE }

    private fun roundedBackground(color: Int, radius: Float) = GradientDrawable().apply { setColor(color); cornerRadius = radius }
    private fun focusBackground() = StateListDrawable().apply {
        addState(intArrayOf(android.R.attr.state_focused), roundedBackground(0x33FFFFFF, dp(8).toFloat()))
        addState(intArrayOf(android.R.attr.state_pressed), roundedBackground(0x33FFFFFF, dp(8).toFloat()))
        addState(intArrayOf(), roundedBackground(Color.TRANSPARENT, dp(8).toFloat()))
    }
    private fun dp(value: Int) = (value * resources.displayMetrics.density).toInt()
}
