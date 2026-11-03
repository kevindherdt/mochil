package net.kdhmedia.bobobooks.hermes

import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioTrack
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import net.kdhmedia.bobobooks.auth.DeviceCredential

/**
 * Speaks her replies. Text arrives while the reply streams; it is cut into sentences, each sentence is fetched from the
 * server as streamed audio the moment it is known (so the next one is ready while the current one plays), and the audio
 * is written to one [AudioTrack] in order. Stopping cuts the sound at once and drops what was not yet played.
 */
class HermesSpeaker(
    private val client: HermesClient,
    private val credential: () -> DeviceCredential?,
    private val voice: () -> String?,
    private val onChange: (speaking: Boolean) -> Unit,
    private val onError: (Throwable) -> Unit = {},
    private val prebufferSeconds: Double = 0.25,
) {
    private class Sentence(val text: String) {
        val rate = CompletableDeferred<Int>()
        val pieces = Channel<ByteArray>(Channel.UNLIMITED)
    }

    private class Reply(val scope: CoroutineScope, val sentences: Channel<Sentence>, var buffer: String = "")

    @Volatile private var reply: Reply? = null
    @Volatile private var track: AudioTrack? = null
    @Volatile private var active = false

    val speaking: Boolean get() = active

    private fun setActive(value: Boolean) { if (active != value) { active = value; onChange(value) } }

    /** Starts a new reply, silencing any earlier one. Feed it with [push] and finish with [end]. */
    fun begin() {
        stop()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
        val current = Reply(scope, Channel(Channel.UNLIMITED))
        reply = current
        setActive(true)
        scope.launch { play(current) }
    }

    fun push(text: String) {
        val current = reply ?: return
        current.buffer += text
        val taken = takeSentences(current.buffer)
        current.buffer = taken.rest
        taken.sentences.forEach { enqueue(current, it) }
    }

    fun end() {
        val current = reply ?: return
        takeSentences(current.buffer, final = true).sentences.forEach { enqueue(current, it) }
        current.buffer = ""
        current.sentences.close()
    }

    /** Reads a finished message from the start. */
    fun speakText(text: String) { begin(); push(text); end() }

    fun stop() {
        val old = reply ?: return
        reply = null
        old.scope.cancel()
        old.sentences.close()
        release()
        setActive(false)
    }

    private fun enqueue(current: Reply, text: String) {
        val sentence = Sentence(text)
        current.sentences.trySend(sentence)
        current.scope.launch {
            val credential = credential()
            try {
                if (credential == null) throw HermesException("This device is not signed in")
                client.speak(credential, text, voice(), { sentence.rate.complete(it) }, { sentence.pieces.trySend(it) })
            } catch (cancelled: kotlinx.coroutines.CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                onError(error)
            } finally {
                sentence.rate.complete(24000)
                sentence.pieces.close()
            }
        }
    }

    private suspend fun play(current: Reply) {
        var framesWritten = 0L
        try {
            for (sentence in current.sentences) {
                val rate = sentence.rate.await()
                val audio = track?.takeIf { it.sampleRate == rate } ?: newTrack(rate).also { release(); track = it; it.play() }
                var first = true
                var waiting = ByteArray(0)
                for (piece in sentence.pieces) {
                    if (first) {
                        // Wait until a little is buffered so the start does not stutter.
                        waiting += piece
                        if (waiting.size / 2.0 / rate < prebufferSeconds) continue
                        first = false
                        framesWritten += write(audio, waiting)
                        waiting = ByteArray(0)
                    } else framesWritten += write(audio, piece)
                }
                if (waiting.isNotEmpty()) framesWritten += write(audio, waiting)
            }
            // Everything is queued: wait for the sound to finish, but never forever.
            val audio = track
            var waited = 0
            while (audio != null && current.scope.isActive && audio.playbackHeadPosition < framesWritten && waited < 600) { delay(50); waited += 1 }
        } finally {
            if (reply === current) { reply = null; release(); setActive(false) }
        }
    }

    private fun write(audio: AudioTrack, bytes: ByteArray): Long {
        var offset = 0
        while (offset < bytes.size) {
            val count = audio.write(bytes, offset, bytes.size - offset)
            if (count <= 0) break
            offset += count
        }
        return offset / 2L
    }

    private fun newTrack(rate: Int): AudioTrack {
        val minimum = AudioTrack.getMinBufferSize(rate, AudioFormat.CHANNEL_OUT_MONO, AudioFormat.ENCODING_PCM_16BIT)
        return AudioTrack.Builder()
            .setAudioAttributes(AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_SPEECH).build())
            .setAudioFormat(AudioFormat.Builder().setSampleRate(rate).setEncoding(AudioFormat.ENCODING_PCM_16BIT).setChannelMask(AudioFormat.CHANNEL_OUT_MONO).build())
            .setBufferSizeInBytes(maxOf(minimum, rate))
            .setTransferMode(AudioTrack.MODE_STREAM)
            .build()
    }

    private fun release() {
        val old = track ?: return
        track = null
        runCatching { old.pause(); old.flush() }
        runCatching { old.release() }
    }
}
