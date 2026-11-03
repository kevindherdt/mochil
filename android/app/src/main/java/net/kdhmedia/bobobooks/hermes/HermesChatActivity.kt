package net.kdhmedia.bobobooks.hermes

import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import net.kdhmedia.bobobooks.ui.theme.BoboBooksTheme

/** The chat with the assistant (Hermes). Opened from the menu when the server offers it to this device. */
class HermesChatActivity : ComponentActivity() {
    private val viewModel: HermesChatViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent { BoboBooksTheme { HermesChatScreen(viewModel, onClose = ::finish) } }
    }

    companion object {
        fun intent(context: Context) = Intent(context, HermesChatActivity::class.java)
    }
}
