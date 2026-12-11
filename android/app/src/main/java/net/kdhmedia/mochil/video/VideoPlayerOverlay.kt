package net.kdhmedia.mochil.video

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.StateListDrawable
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.widget.FrameLayout
import android.widget.ImageButton
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import net.kdhmedia.mochil.R
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion

@android.annotation.SuppressLint("ViewConstructor")
internal class VideoPlayerOverlay(
    context: Context,
    onClose: () -> Unit,
    onRotate: () -> Unit,
    onAudioTracks: () -> Unit,
    onSubtitleTracks: () -> Unit,
    onPictureInPicture: () -> Unit,
    onPlaybackSpeed: () -> Unit = {},
    onVersions: () -> Unit = {},
    versionCount: Int = 0,
    title: String = "",
    television: Boolean = false,
) : FrameLayout(context) {
    private val isTelevision = television
    private var customControls = true
    private var audioAvailable = false
    private var subtitlesAvailable = false
    private val audioAction: TextView = menuAction("Audio track", R.drawable.ic_player_audio) { onAudioTracks() }
    private val subtitleAction: TextView = menuAction("Subtitle track", R.drawable.ic_player_subtitles) { onSubtitleTracks() }
    // The copies of the title now playing. Hidden until the entry says it has more than one, because a title with a
    // single copy has nothing to choose and an entry that cannot say would open an empty panel.
    private val versionsAction: TextView = menuAction("Versions", R.drawable.ic_player_versions) { onVersions() }
    private val menu: LinearLayout = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.END
        setPadding(dp(6), dp(6), dp(6), dp(6))
        background = roundedBackground(0xE61A1A1E.toInt(), dp(12).toFloat())

        // A TV is never turned on its side and rarely floats a window, so those entries only clutter its menu.
        // On mobile, audio, subtitles and rotate live in the bottom bar, so this settings menu does not
        // duplicate them. There is no Close entry: Back (and the arrow in the title bar) already leaves the video.
        addView(menuAction("Playback speed", R.drawable.ic_player_speed) { onPlaybackSpeed() })
        if (!isTelevision) addView(menuAction("Picture in picture", R.drawable.ic_player_pip) { onPictureInPicture() })
        addView(versionsAction)
        visibility = GONE
    }
    private val trackMenu = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        setPadding(dp(6), dp(6), dp(6), dp(6))
        background = roundedBackground(0xE61A1A1E.toInt(), dp(12).toFloat())
        if (isTelevision) {
            addView(audioAction)
            addView(subtitleAction)
        }
        visibility = GONE
    }
    private val tracks = ImageButton(context).apply {
        setImageResource(R.drawable.ic_player_subtitles)
        contentDescription = "Audio and subtitles"
        setColorFilter(Color.WHITE)
        background = focusBackground()
        setOnClickListener { toggleMenu(trackMenu, this) }
        visibility = GONE
    }
    private val more = ImageButton(context).apply {
        setImageResource(R.drawable.ic_player_settings)
        contentDescription = "Settings"
        setColorFilter(Color.WHITE)
        background = focusBackground()
        setOnClickListener { toggleMenu(menu, this) }
        visibility = GONE
    }
    private val back = ImageButton(context).apply {
        setImageResource(R.drawable.ic_player_back)
        contentDescription = "Back"
        setColorFilter(Color.WHITE)
        background = focusBackground()
        setOnClickListener { onClose() }
        visibility = GONE
    }
    private val heading = TextView(context).apply {
        text = title
        setTextColor(Color.WHITE)
        textSize = 17f
        maxLines = 1
        ellipsize = android.text.TextUtils.TruncateAt.END
        visibility = GONE
    }
    private val subtitleLabel = labelled("Subtitles", R.drawable.ic_player_subtitles) { onSubtitleTracks() }
    private val audioLabel = labelled("Audio tracks", R.drawable.ic_player_audio) { onAudioTracks() }
    // Rotate sits beside the track buttons rather than inside the settings menu: it is used mid-film, so it
    // gets one tap, and an icon alone is enough because the glyph is unambiguous.
    private val rotateButton = ImageButton(context).apply {
        setImageResource(R.drawable.ic_player_rotate)
        contentDescription = "Rotate"
        setColorFilter(Color.WHITE)
        background = focusBackground()
        setOnClickListener { onRotate() }
        layoutParams = LinearLayout.LayoutParams(dp(48), LinearLayout.LayoutParams.MATCH_PARENT)
    }
    private val bottomRow = LinearLayout(context).apply {
        orientation = LinearLayout.HORIZONTAL
        setPadding(dp(8), 0, dp(64), 0)
        addView(subtitleLabel)
        addView(audioLabel)
        addView(rotateButton)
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

    /**
     * The copies of the title now playing, shown over the picture when the person asks to pick one.
     *
     * A debrid title can list a hundred copies, so the rows live in a scroll view whose height follows what was listed
     * up to a ceiling: a menu-sized box for two copies, a full-height one for a hundred. Each playable row is focusable
     * by itself, which is what gives a remote something to walk; a notice row keeps the server's sentence and is never
     * focusable, because it describes a copy that does not exist.
     */
    private val versionHeading = TextView(context).apply {
        setTextColor(Color.WHITE)
        textSize = 17f
        setPadding(dp(16), dp(12), dp(16), dp(4))
    }
    private val versionRows = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    private val versionScroll = ScrollView(context).apply {
        isFocusable = false
        addView(versionRows, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
    }
    private val versionPanel = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        background = roundedBackground(0xE618181B.toInt(), dp(12).toFloat())
        addView(versionHeading, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        addView(versionScroll, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        visibility = GONE
    }

    init {
        isClickable = false
        if (!television) {
            addView(back, LayoutParams(dp(48), dp(48), Gravity.TOP or Gravity.START).apply { topMargin = dp(12); marginStart = dp(12) })
            addView(heading, LayoutParams(LayoutParams.MATCH_PARENT, dp(48), Gravity.TOP or Gravity.START).apply { topMargin = dp(12); marginStart = dp(68); marginEnd = dp(72) }.also { heading.gravity = Gravity.CENTER_VERTICAL })
        }
        if (!television) addView(bottomRow, LayoutParams(LayoutParams.MATCH_PARENT, dp(48), Gravity.BOTTOM or Gravity.START).apply { bottomMargin = dp(8) })
        // One settings gear: bottom-right on a phone, in the same row as the other bottom-bar buttons; top-right on TV.
        if (television) addView(more, LayoutParams(dp(48), dp(48), Gravity.TOP or Gravity.END).apply { topMargin = dp(12); marginEnd = dp(12) })
        else addView(more, LayoutParams(dp(48), dp(48), Gravity.BOTTOM or Gravity.END).apply { bottomMargin = dp(8); marginEnd = dp(8) })
        if (television) addView(tracks, LayoutParams(dp(48), dp(48), Gravity.TOP or Gravity.END).apply { topMargin = dp(12); marginEnd = dp(64) })
        addView(menu, if (television) LayoutParams(dp(210), LayoutParams.WRAP_CONTENT, Gravity.TOP or Gravity.END).apply { topMargin = dp(68); marginEnd = dp(12) }
        else LayoutParams(dp(230), LayoutParams.WRAP_CONTENT, Gravity.BOTTOM or Gravity.END).apply { bottomMargin = dp(64); marginEnd = dp(8) })
        if (television) addView(trackMenu, LayoutParams(dp(210), LayoutParams.WRAP_CONTENT, Gravity.TOP or Gravity.END).apply { topMargin = dp(68); marginEnd = dp(12) })
        addView(messagePanel, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT, Gravity.BOTTOM or Gravity.CENTER_HORIZONTAL).apply { marginStart = dp(24); marginEnd = dp(24); bottomMargin = dp(190) })
        addView(
            versionPanel,
            LayoutParams(if (television) dp(560) else LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.CENTER).apply {
                marginStart = dp(24)
                marginEnd = dp(24)
            },
        )
        refreshAvailability()
        setVersionCount(versionCount)
    }

    fun setTitle(value: String) { heading.text = value }

    /**
     * How many copies the title now playing lists. The menu entry appears only when there is a choice to make, and it is
     * set again when the queue moves to another episode, because each title carries its own copies.
     */
    fun setVersionCount(count: Int) {
        val choices = count.coerceAtLeast(0)
        versionsAction.text = if (choices > 1) "Versions ($choices)" else "Versions"
        versionsAction.contentDescription = versionsAction.text
        versionsAction.visibility = if (choices > 1) VISIBLE else GONE
        if (choices <= 1 && versionPanel.visibility == VISIBLE) closeVersions()
    }

    /**
     * Shows [versions] in the server's own order — that order is the person's formatter ranking — and hands the row a
     * person picks to [onPick]. A row without a link of its own is drawn as the sentence the server sent and is not
     * focusable, so a remote can never land on a copy that cannot play.
     */
    fun showVersions(versions: List<VideoPlaybackVersion>, onPick: (VideoPlaybackVersion) -> Unit) {
        versionRows.removeAllViews()
        var choices = 0
        var height = 0
        versions.forEach { version ->
            val title = version.label.ifBlank { "Untitled copy" }
            val details = version.details.joinToString(" · ")
            height += dp(if (details.isBlank()) 44 else 64)
            versionRows.addView(
                TextView(context).apply {
                    text = if (details.isBlank()) title else "$title\n$details"
                    setTextColor(if (version.playable) Color.WHITE else 0xFF9A9AA0.toInt())
                    textSize = 15f
                    gravity = Gravity.CENTER_VERTICAL
                    setPadding(dp(16), dp(8), dp(16), dp(8))
                    maxLines = 3
                    ellipsize = TextUtils.TruncateAt.END
                    contentDescription = if (version.playable) "$title, ${details.ifBlank { "ready to play" }}" else "$title, not available"
                    isFocusable = version.playable
                    if (version.playable) {
                        choices += 1
                        background = focusBackground()
                        setOnClickListener { closeVersions(); onPick(version) }
                    }
                    layoutParams = LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT)
                },
            )
        }
        versionHeading.text = "Versions ($choices)"
        versionScroll.layoutParams = LinearLayout.LayoutParams(
            LayoutParams.MATCH_PARENT,
            height.coerceIn(dp(96), dp(if (isTelevision) 420 else 300)),
        )
        closeMenu()
        versionPanel.visibility = VISIBLE
        (0 until versionRows.childCount).map { versionRows.getChildAt(it) }
            .firstOrNull { it.isFocusable }?.requestFocus()
    }

    fun closeVersions() { versionPanel.visibility = GONE }

    /** The Mochil controller could not be built; the stock one is showing, so say why in the title bar. */
    fun useStockControls(reason: String) {
        customControls = false
        heading.maxLines = 4
        heading.textSize = 11f
        heading.text = reason
    }

    fun setControlsVisible(visible: Boolean) {
        more.visibility = if (visible) VISIBLE else GONE
        tracks.visibility = if (visible && isTelevision && (audioAvailable || subtitlesAvailable)) VISIBLE else GONE
        val bar = if (visible && !isTelevision) VISIBLE else GONE
        back.visibility = bar
        bottomRow.visibility = if (customControls) bar else GONE
        heading.visibility = bar
        if (!visible) closeMenu()
    }

    fun setTrackAvailability(audio: Boolean, subtitles: Boolean) {
        audioAvailable = audio
        subtitlesAvailable = subtitles
        refreshAvailability()
        tracks.visibility = if (more.visibility == VISIBLE && isTelevision && (audio || subtitles)) VISIBLE else GONE
        if (!audio && !subtitles && trackMenu.visibility == VISIBLE) { closeMenu(); more.requestFocus() }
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
        audioLabel.visibility = if (audioAvailable) VISIBLE else GONE
        subtitleLabel.visibility = if (subtitlesAvailable) VISIBLE else GONE
    }

    private fun menuAction(label: String, icon: Int, action: () -> Unit): TextView = TextView(context).apply {
        text = label
        setCompoundDrawablesRelativeWithIntrinsicBounds(icon, 0, 0, 0)
        compoundDrawablePadding = dp(16)
        contentDescription = label
        setTextColor(Color.WHITE)
        textSize = 16f
        gravity = Gravity.CENTER_VERTICAL
        setPadding(dp(16), dp(12), dp(16), dp(12))
        isFocusable = true
        background = focusBackground()
        setOnClickListener { dismissMenu(); action() }
        layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(48))
    }

    private fun labelled(label: String, icon: Int, action: () -> Unit): TextView = TextView(context).apply {
        text = label
        contentDescription = label
        setTextColor(Color.WHITE)
        textSize = 14f
        gravity = Gravity.CENTER_VERTICAL
        compoundDrawablePadding = dp(8)
        setCompoundDrawablesRelativeWithIntrinsicBounds(icon, 0, 0, 0)
        setPadding(dp(10), 0, dp(12), 0)
        isFocusable = true
        background = focusBackground()
        setOnClickListener { action() }
        layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.MATCH_PARENT)
    }

    private fun toggleMenu(target: LinearLayout, anchor: View) {
        if (target.visibility == VISIBLE) { closeMenu(); anchor.requestFocus(); return }
        closeMenu()
        target.visibility = VISIBLE
        (0 until target.childCount).map { target.getChildAt(it) }.firstOrNull { it.visibility == VISIBLE }?.requestFocus()
    }

    fun dismissMenu(): Boolean {
        if (versionPanel.visibility == VISIBLE) {
            closeVersions()
            more.requestFocus()
            return true
        }
        val anchor = when {
            trackMenu.visibility == VISIBLE -> tracks
            menu.visibility == VISIBLE -> more
            else -> return false
        }
        closeMenu()
        anchor.requestFocus()
        return true
    }

    private fun closeMenu() { menu.visibility = GONE; trackMenu.visibility = GONE }

    private fun roundedBackground(color: Int, radius: Float) = GradientDrawable().apply { setColor(color); cornerRadius = radius }
    private fun focusBackground() = StateListDrawable().apply {
        addState(intArrayOf(android.R.attr.state_focused), roundedBackground(0x33FFFFFF, dp(8).toFloat()))
        addState(intArrayOf(android.R.attr.state_pressed), roundedBackground(0x33FFFFFF, dp(8).toFloat()))
        addState(intArrayOf(), roundedBackground(Color.TRANSPARENT, dp(8).toFloat()))
    }
    private fun dp(value: Int) = (value * resources.displayMetrics.density).toInt()
}
