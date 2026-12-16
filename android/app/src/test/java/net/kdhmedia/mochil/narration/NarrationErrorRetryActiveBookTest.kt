package net.kdhmedia.mochil.narration

import androidx.media3.common.Player
import java.lang.reflect.Proxy
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class NarrationErrorRetryActiveBookTest {
    private fun fakePlayer(calls: MutableList<String>): Player =
        Proxy.newProxyInstance(Player::class.java.classLoader, arrayOf(Player::class.java)) { _, method, _ ->
            calls += method.name
            when (method.returnType) {
                java.lang.Boolean.TYPE -> false
                java.lang.Integer.TYPE -> 0
                java.lang.Long.TYPE -> 0L
                java.lang.Float.TYPE -> 0f
                else -> null
            }
        } as Player

    @Test fun recoverableErrorKeepsActiveBookWhileFinalFailureAndEndClearIt() {
        val preferences = NarrationPreferences(RuntimeEnvironment.getApplication())
        preferences.saveActiveBook("library/book")
        val calls = mutableListOf<String>()
        val player = fakePlayer(calls)
        val session = NarrationPlaybackSession(preferences)

        // ExoPlayer goes idle while reporting a sentence error; narration immediately moves on to
        // the next item, so the book is still being read aloud.
        session.onPlaybackStateChanged(Player.STATE_IDLE)
        assertEquals("library/book", preferences.activeBook())

        session.onPlayerError(player)
        assertEquals("library/book", preferences.activeBook())
        assertEquals(listOf("seekToNextMediaItem", "prepare", "play"), calls)

        session.onPlayerError(player)
        session.onPlayerError(player)
        assertEquals("library/book", preferences.activeBook())

        calls.clear()
        session.onPlayerError(player)
        assertEquals("too many sentence failures stop narration and clear the active book", "", preferences.activeBook())
        assertEquals(listOf("stop"), calls)

        preferences.saveActiveBook("library/book")
        session.onPlaybackStateChanged(Player.STATE_ENDED)
        assertEquals("reaching the end clears the active book", "", preferences.activeBook())
    }
}
