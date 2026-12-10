package net.kdhmedia.mochil.ui

import android.view.KeyEvent
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import net.kdhmedia.mochil.playback.PlaybackViewModel

/** What a remote's transport keys mean, decided independently of what is playing. */
internal enum class TvMediaKeyCommand { PlayPause, Play, Pause, Stop, Next, Previous }

internal fun tvMediaKeyCommand(keyCode: Int): TvMediaKeyCommand? = when (keyCode) {
    KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE, KeyEvent.KEYCODE_HEADSETHOOK -> TvMediaKeyCommand.PlayPause
    KeyEvent.KEYCODE_MEDIA_PLAY -> TvMediaKeyCommand.Play
    KeyEvent.KEYCODE_MEDIA_PAUSE -> TvMediaKeyCommand.Pause
    KeyEvent.KEYCODE_MEDIA_STOP -> TvMediaKeyCommand.Stop
    KeyEvent.KEYCODE_MEDIA_NEXT, KeyEvent.KEYCODE_MEDIA_SKIP_FORWARD -> TvMediaKeyCommand.Next
    KeyEvent.KEYCODE_MEDIA_PREVIOUS, KeyEvent.KEYCODE_MEDIA_SKIP_BACKWARD -> TvMediaKeyCommand.Previous
    else -> null
}

/** The audio transport a media key drives; tests implement it to see the key arrive. */
internal interface TvTransport {
    fun onMediaKey(command: TvMediaKeyCommand)
}

internal fun playbackTransport(playbackViewModel: PlaybackViewModel): TvTransport = object : TvTransport {
    override fun onMediaKey(command: TvMediaKeyCommand) {
        when (command) {
            TvMediaKeyCommand.PlayPause -> playbackViewModel.toggle()
            TvMediaKeyCommand.Play -> playbackViewModel.play()
            TvMediaKeyCommand.Pause -> playbackViewModel.pause()
            // Stop is the same end state as the Stop button: the player is cleared and the session goes with it.
            TvMediaKeyCommand.Stop -> playbackViewModel.closePlayback()
            TvMediaKeyCommand.Next -> playbackViewModel.next()
            TvMediaKeyCommand.Previous -> playbackViewModel.previous()
        }
    }
}

/**
 * Root handler for a television remote's transport keys.
 *
 * While the app is in front the platform delivers these to the Activity, not to the background session, so the app has
 * to answer them itself; the media session only ever saw them once the app was off screen. It sits at the root because
 * a remote's play and stop keys are not aimed at the dock -- they have to work from every screen, whatever has focus.
 *
 * Both the press and its release are consumed: this is the only handler, and an unconsumed release is a second chance
 * for the platform to act on the same key. A held key is consumed without repeating, so a finger on the button cannot
 * toggle playback once per repeat.
 */
internal fun Modifier.tvMediaKeys(transport: TvTransport): Modifier = onPreviewKeyEvent { event ->
    val command = tvMediaKeyCommand(event.nativeKeyEvent.keyCode) ?: return@onPreviewKeyEvent false
    if (event.type == KeyEventType.KeyDown && event.nativeKeyEvent.repeatCount == 0) transport.onMediaKey(command)
    true
}
