package net.kdhmedia.bobobooks.video

import android.content.Context
import net.kdhmedia.bobobooks.auth.DeviceCredential
import net.kdhmedia.bobobooks.auth.EncryptedPayloadStore
import net.kdhmedia.bobobooks.diagnostics.PerformanceDiagnostics

/** Synchronous commit is explicit: null/false never promises a durable checkpoint. */
internal class VideoProgressJournal(
    private val owner: String,
    private val load: () -> ByteArray?,
    private val persist: (ByteArray) -> Boolean,
) {
    fun entries(): List<PendingVideoProgress> = synchronized(journalLock) { read() }

    fun put(value: PendingVideoProgress): PendingVideoProgress? = synchronized(journalLock) {
        if (value.owner != owner || !value.valid()) return@synchronized null
        runCatching {
            val merged = mergePendingVideoProgress(read(), value)
            if (persist(encodePendingVideoProgress(merged))) merged.last() else null
        }.getOrNull()
    }

    fun removeIfCurrent(value: PendingVideoProgress): Boolean = synchronized(journalLock) {
        if (value.owner != owner) return@synchronized false
        runCatching {
            val current = read()
            val retained = current.filterNot { it == value }
            if (retained.size == current.size) false else persist(encodePendingVideoProgress(retained))
        }.getOrDefault(false)
    }

    private fun read(): List<PendingVideoProgress> =
        load()?.let(::decodePendingVideoProgressStrict).orEmpty().filter { it.owner == owner }

    // Multiple player instances may briefly overlap during activity recreation.
    private companion object { val journalLock = Any() }
}

internal fun createVideoProgressJournal(context: Context, credential: DeviceCredential): VideoProgressJournal {
    val owner = videoProgressOwner(credential)
    val storage = EncryptedPayloadStore(
        context.applicationContext, "video_progress_outbox_$owner", "bobobooks_video_progress_outbox",
        maxPlaintextBytes = MAX_VIDEO_PROGRESS_JOURNAL_BYTES,
    )
    return VideoProgressJournal(owner, storage::loadStrict, storage::save)
}

internal fun videoProgressJournalOrNull(context: Context, credential: DeviceCredential): VideoProgressJournal? =
    runCatching { createVideoProgressJournal(context, credential) }.getOrElse {
        PerformanceDiagnostics.record("storage", "video_progress_unavailable")
        null
    }
