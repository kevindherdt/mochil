package net.kdhmedia.mochil.ui

import android.view.KeyEvent
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Button
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performKeyInput
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.pressKey
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The remote's transport keys are answered by the app because the platform hands them to whichever app is in front,
 * not to the media session it left in the background. These tests drive the keys through the root modifier and read
 * the state the transport ended in -- a handler that exists but does nothing is the bug this replaces.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class TvMediaKeyTest {
    @get:Rule val compose = createComposeRule()

    private class RecordingTransport : TvTransport {
        val commands = mutableListOf<TvMediaKeyCommand>()
        var playing by mutableStateOf(false)

        override fun onMediaKey(command: TvMediaKeyCommand) {
            commands += command
            when (command) {
                TvMediaKeyCommand.PlayPause -> playing = !playing
                TvMediaKeyCommand.Play -> playing = true
                TvMediaKeyCommand.Pause -> playing = false
                TvMediaKeyCommand.Stop -> playing = false
                TvMediaKeyCommand.Next, TvMediaKeyCommand.Previous -> Unit
            }
        }
    }

    private fun content(transport: RecordingTransport) = compose.setContent {
        Box(Modifier.fillMaxSize().tvMediaKeys(transport)) {
            Button(onClick = {}, modifier = Modifier.testTag("grid")) {
                Text(if (transport.playing) "Playing" else "Paused")
            }
        }
    }

    private fun focusGrid() {
        compose.onNodeWithTag("grid").performSemanticsAction(SemanticsActions.RequestFocus).assertIsFocused()
    }

    @Test fun `play pause key toggles playback while a grid item has focus`() {
        val transport = RecordingTransport()
        content(transport)
        focusGrid()

        compose.onNodeWithTag("grid").performKeyInput { pressKey(Key.MediaPlayPause) }
        compose.onNodeWithText("Playing").assertExists()

        compose.onNodeWithTag("grid").performKeyInput { pressKey(Key.MediaPlayPause) }
        compose.onNodeWithText("Paused").assertExists()

        // One command per press: the release of the same key must not act a second time.
        assertEquals(listOf(TvMediaKeyCommand.PlayPause, TvMediaKeyCommand.PlayPause), transport.commands)
    }

    @Test fun `stop key stops playback from a focused grid item`() {
        val transport = RecordingTransport()
        content(transport)
        focusGrid()

        compose.onNodeWithTag("grid").performKeyInput { pressKey(Key.MediaPlay) }
        compose.onNodeWithText("Playing").assertExists()

        compose.onNodeWithTag("grid").performKeyInput { pressKey(Key.MediaStop) }
        compose.onNodeWithText("Paused").assertExists()
        assertEquals(listOf(TvMediaKeyCommand.Play, TvMediaKeyCommand.Stop), transport.commands)
    }

    @Test fun `transport keys reach the controller from whatever screen has focus`() {
        val transport = RecordingTransport()
        content(transport)
        focusGrid()

        compose.onNodeWithTag("grid").performKeyInput { pressKey(Key.MediaNext) }
        compose.onNodeWithTag("grid").performKeyInput { pressKey(Key.MediaPrevious) }

        assertEquals(listOf(TvMediaKeyCommand.Next, TvMediaKeyCommand.Previous), transport.commands)
    }

    /**
     * Nothing playing is the case the remote used to lose keys in: with no session there is nothing to act on, and a
     * key that fell through to the grid would open whatever had focus instead. The transport still absorbs it.
     */
    @Test fun `a transport key is swallowed when there is nothing to play`() {
        val transport = RecordingTransport()
        var clicks = 0
        compose.setContent {
            Box(Modifier.fillMaxSize().tvMediaKeys(transport)) {
                Button(onClick = { clicks++ }, modifier = Modifier.testTag("grid")) { Text("Paused") }
            }
        }
        focusGrid()

        compose.onNodeWithTag("grid").performKeyInput { pressKey(Key.MediaPlayPause) }
        compose.onNodeWithTag("grid").performKeyInput { pressKey(Key.MediaStop) }
        assertEquals("a transport key must not activate the focused control", 0, clicks)

        // The same control is still reachable: only the mapped keys are taken.
        compose.onNodeWithTag("grid").performKeyInput { pressKey(Key.DirectionCenter) }
        assertEquals(1, clicks)
        assertEquals(listOf(TvMediaKeyCommand.PlayPause, TvMediaKeyCommand.Stop), transport.commands)
    }

    @Test fun `navigation keys are left to the focus system`() {
        val transport = RecordingTransport()
        content(transport)
        focusGrid()

        compose.onNodeWithTag("grid").performKeyInput { pressKey(Key.DirectionRight) }

        assertEquals(emptyList<TvMediaKeyCommand>(), transport.commands)
        compose.onNodeWithTag("grid").assertIsFocused()
    }

    @Test fun `every remote transport keycode has one meaning`() {
        assertEquals(TvMediaKeyCommand.PlayPause, tvMediaKeyCommand(KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE))
        assertEquals(TvMediaKeyCommand.PlayPause, tvMediaKeyCommand(KeyEvent.KEYCODE_HEADSETHOOK))
        assertEquals(TvMediaKeyCommand.Play, tvMediaKeyCommand(KeyEvent.KEYCODE_MEDIA_PLAY))
        assertEquals(TvMediaKeyCommand.Pause, tvMediaKeyCommand(KeyEvent.KEYCODE_MEDIA_PAUSE))
        assertEquals(TvMediaKeyCommand.Stop, tvMediaKeyCommand(KeyEvent.KEYCODE_MEDIA_STOP))
        assertEquals(TvMediaKeyCommand.Next, tvMediaKeyCommand(KeyEvent.KEYCODE_MEDIA_NEXT))
        assertEquals(TvMediaKeyCommand.Previous, tvMediaKeyCommand(KeyEvent.KEYCODE_MEDIA_PREVIOUS))
        assertEquals(null, tvMediaKeyCommand(KeyEvent.KEYCODE_DPAD_CENTER))
        assertEquals(null, tvMediaKeyCommand(KeyEvent.KEYCODE_VOLUME_UP))
    }
}
