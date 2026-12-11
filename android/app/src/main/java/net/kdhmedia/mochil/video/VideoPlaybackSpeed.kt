package net.kdhmedia.mochil.video

import android.app.AlertDialog
import android.content.Context
import androidx.media3.common.Player
import net.kdhmedia.mochil.R

/** Seek step of the skip buttons, both directions: the same number on the button, in the label and on the player. */
internal const val VIDEO_SKIP_MS = 15_000L

internal val videoPlaybackSpeeds = floatArrayOf(0.5f, 0.75f, 1f, 1.25f, 1.5f, 2f)

internal fun videoPlaybackSpeedLabel(speed: Float): String =
    if (speed == 1f) "Normal" else "${speed.toString().trimEnd('0').trimEnd('.')}×"

/** The speed picker behind Settings → Playback speed. It replaces the stock controller's gear, which only held this. */
internal fun showVideoPlaybackSpeed(context: Context, player: Player) {
    val checked = videoPlaybackSpeeds.indexOfFirst { it == player.playbackParameters.speed }
    AlertDialog.Builder(context, R.style.Theme_Mochil_TrackDialog)
        .setTitle("Playback speed")
        .setSingleChoiceItems(videoPlaybackSpeeds.map(::videoPlaybackSpeedLabel).toTypedArray(), checked) { dialog, which ->
            player.setPlaybackSpeed(videoPlaybackSpeeds[which])
            dialog.dismiss()
        }
        .show()
}
