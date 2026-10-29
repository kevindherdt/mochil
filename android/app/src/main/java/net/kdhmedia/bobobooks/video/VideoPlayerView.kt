package net.kdhmedia.bobobooks.video

import android.app.Activity
import android.widget.ImageView
import androidx.media3.common.Player
import androidx.media3.ui.PlayerView
import net.kdhmedia.bobobooks.R

/**
 * The player surface. Phones get the BoboBooks controller layout; television keeps the stock
 * controller, whose focus handling is built for a remote.
 */
internal fun newPlayerView(activity: Activity, television: Boolean, player: Player, overlay: VideoPlayerOverlay): PlayerView {
    if (television) return PlayerView(activity).apply { this.player = player }
    val inflated = runCatching { activity.layoutInflater.inflate(R.layout.bobo_player_view, null) as PlayerView }
    val view = inflated.getOrNull() ?: run {
        val error = generateSequence<Throwable>(inflated.exceptionOrNull()) { it.cause }.toList()
        overlay.useStockControls(error.joinToString(" <- ") { "${it.javaClass.simpleName}: ${it.message}".take(110) })
        return PlayerView(activity).apply { this.player = player }
    }
    val icon = view.findViewById<ImageView>(R.id.bobo_play_icon)
    fun paint() = icon.setImageResource(if (player.playWhenReady && player.playbackState != Player.STATE_ENDED) R.drawable.ic_player_pause else R.drawable.ic_player_play)
    player.addListener(object : Player.Listener {
        override fun onEvents(player: Player, events: Player.Events) = paint()
    })
    paint()
    return view.apply { this.player = player }
}
