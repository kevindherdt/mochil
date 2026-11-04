package net.kdhmedia.bobobooks.hermes

import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import net.kdhmedia.bobobooks.audio.AudioClient
import net.kdhmedia.bobobooks.audio.AudioTrack
import net.kdhmedia.bobobooks.auth.DeviceCredentialStore
import net.kdhmedia.bobobooks.playback.PlaybackViewModel
import net.kdhmedia.bobobooks.ui.theme.BoboBooksTheme

/** The chat with the assistant (Hermes). Opened from the menu when the server offers it to this device. */
class HermesChatActivity : ComponentActivity() {
    private val viewModel: HermesChatViewModel by viewModels()
    private val playback: PlaybackViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent { BoboBooksTheme { HermesChatScreen(viewModel, onClose = ::finish, onPlayCard = ::playCard) } }
    }

    /** A Play card starts the item in the app's own player, so it keeps going with the screen off. */
    private fun playCard(card: HermesCard) {
        viewModel.stopSpeaking() // a "tap Play" sentence read out after the song started is only noise
        val credential = DeviceCredentialStore(this).load() ?: return
        val track = AudioTrack(id = card.id, libraryId = card.library, title = card.title, artist = card.subtitle, album = "", durationSeconds = 0.0, libraryKind = card.kind)
        val client = AudioClient()
        playback.play(listOf(track), track, streamUrl = { client.streamUrl(credential, it) })
    }

    companion object {
        fun intent(context: Context) = Intent(context, HermesChatActivity::class.java)
    }
}
