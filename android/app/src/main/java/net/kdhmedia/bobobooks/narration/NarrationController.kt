package net.kdhmedia.bobobooks.narration

import android.content.ComponentName
import android.content.Context
import android.os.Bundle
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.content.ContextCompat
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.session.MediaController
import androidx.media3.session.SessionCommand
import androidx.media3.session.SessionToken
import net.kdhmedia.bobobooks.auth.DeviceCredential

/** What the reader shows of narration. */
data class NarrationUi(
    val voices: List<NarrationVoice> = emptyList(),
    val voice: String = "",
    val speed: Float = 1f,
    val active: Boolean = false,
    val playing: Boolean = false,
    val sleepText: String = "",
)

/** The sentence being read, as the reader needs it to draw and follow it. */
data class NarrationPlace(val href: String, val progression: Double, val before: String, val text: String, val after: String)

/**
 * The reader's end of narration: it asks the service to read this book from the current page and
 * reports the sentence being read. The service keeps going when the reader is not on screen.
 */
class NarrationController(
    private val context: Context,
    private val preferences: NarrationPreferences,
    private val bookId: String,
    private val libraryId: String,
    private val progressKey: String,
    private val bookTitle: String,
    private val onPlace: (NarrationPlace?) -> Unit,
) {
    var ui by mutableStateOf(NarrationUi())
        private set
    private var controller: MediaController? = null
    private var defaultVoice = ""
    private var lastPlace: NarrationPlace? = null

    /** Connects to the service. [status] is null when narration is off or not set up, and the reader then shows nothing. */
    fun connect(status: NarrationStatus?) {
        if (status == null || controller != null) return
        defaultVoice = status.defaultVoice
        val saved = preferences.voice()
        val voice = if (status.voices.any { it.id == saved }) saved else status.defaultVoice
        ui = ui.copy(voices = status.voices, voice = voice, speed = preferences.speed())
        // Reading aloud is an extra: if the player cannot be reached the reader simply goes without it.
        val future = runCatching {
            MediaController.Builder(context, SessionToken(context, ComponentName(context, NarrationService::class.java))).buildAsync()
        }.getOrNull() ?: return
        future.addListener({
            val connected = runCatching { future.get() }.getOrNull() ?: return@addListener
            controller = connected
            connected.addListener(object : Player.Listener {
                override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) { follow(mediaItem) }
                override fun onIsPlayingChanged(isPlaying: Boolean) { refresh() }
                override fun onPlaybackStateChanged(playbackState: Int) { refresh() }
            })
            // The service may already be reading this book: the reader came back to it.
            if (belongsHere(connected.currentMediaItem)) follow(connected.currentMediaItem)
            refresh()
        }, ContextCompat.getMainExecutor(context))
    }

    private fun belongsHere(item: MediaItem?): Boolean {
        val extras = item?.mediaMetadata?.extras ?: return false
        return extras.getString(NarrationService.BOOK) == bookId && extras.getString(NarrationService.LIBRARY) == libraryId
    }

    private fun refresh() {
        val c = controller ?: return
        val here = belongsHere(c.currentMediaItem)
        ui = ui.copy(active = here && c.playbackState != Player.STATE_IDLE && c.playbackState != Player.STATE_ENDED, playing = here && c.isPlaying)
    }

    private fun follow(item: MediaItem?) {
        if (!belongsHere(item)) { lastPlace = null; onPlace(null); return }
        val e = item?.mediaMetadata?.extras ?: return
        val place = NarrationPlace(e.getString(NarrationService.HREF).orEmpty(), e.getDouble(NarrationService.PROGRESSION), e.getString(NarrationService.BEFORE).orEmpty(), e.getString(NarrationService.TEXT).orEmpty(), e.getString(NarrationService.AFTER).orEmpty())
        lastPlace = place
        onPlace(place)
        refresh()
    }

    /** Starts reading at this page, or pauses and resumes what is already being read. */
    fun toggle(href: String, progression: Double) {
        val c = controller ?: return
        if (belongsHere(c.currentMediaItem) && c.playbackState != Player.STATE_IDLE && c.playbackState != Player.STATE_ENDED) {
            if (c.isPlaying) c.pause() else c.play()
        } else start(href, progression)
    }

    private fun start(href: String, progression: Double) {
        val c = controller ?: return
        val args = Bundle().apply {
            putString(NarrationService.LIBRARY, libraryId); putString(NarrationService.BOOK, bookId)
            putString(NarrationService.TITLE, bookTitle); putString(NarrationService.PROGRESS_KEY, progressKey)
            putString(NarrationService.HREF, href); putDouble(NarrationService.PROGRESSION, if (progression.isFinite()) progression else 0.0)
            putString(NarrationService.VOICE, ui.voice.ifEmpty { defaultVoice }); putFloat(NarrationService.SPEED, ui.speed)
        }
        c.sendCustomCommand(NarrationService.START, args)
    }

    fun stop() {
        controller?.run { if (belongsHere(currentMediaItem)) { stop(); clearMediaItems() } }
        lastPlace = null
        onPlace(null)
        refresh()
    }

    /** Changes voice: the sentence being read is read again in the new voice. */
    fun setVoice(id: String) {
        preferences.saveVoice(id)
        ui = ui.copy(voice = id)
        val place = lastPlace
        if (ui.active && place != null) start(place.href, place.progression)
    }

    fun setSpeed(speed: Float) {
        preferences.saveSpeed(speed)
        ui = ui.copy(speed = speed)
        controller?.setPlaybackSpeed(speed)
    }

    fun setSleep(sleep: NarrationSleep) {
        val args = Bundle().apply {
            when (sleep) {
                NarrationSleep.Off -> putString(NarrationService.SLEEP_KIND, "off")
                is NarrationSleep.After -> { putString(NarrationService.SLEEP_KIND, "after"); putInt(NarrationService.SLEEP_MINUTES, sleep.minutes) }
                NarrationSleep.EndOfChapter -> putString(NarrationService.SLEEP_KIND, "chapter")
            }
        }
        controller?.sendCustomCommand(NarrationService.SLEEP, args)
        ui = ui.copy(sleepText = when (sleep) {
            NarrationSleep.Off -> ""
            is NarrationSleep.After -> "Sleep timer: ${sleep.minutes} min"
            NarrationSleep.EndOfChapter -> "Sleep timer: end of chapter"
        })
    }

    /** The place being read right now, for catching the reader up after it was away. */
    fun currentPlace() { follow(controller?.currentMediaItem) }

    fun release() {
        controller?.release()
        controller = null
    }
}
