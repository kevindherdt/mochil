package net.kdhmedia.bobobooks.catalogue

import java.net.HttpURLConnection
import java.net.URI
import java.net.URLEncoder
import net.kdhmedia.bobobooks.auth.DeviceCredential
import org.json.JSONObject

/** The reader's own label for a book, in the order the book menu lists them. */
internal enum class ReadingStatus(val wire: String, val label: String) {
    Reading("reading", "Reading"),
    Read("read", "Read"),
    OnHold("on_hold", "On hold"),
    Dropped("dropped", "Dropped"),
    Unread("unread", "Unread"),
}

internal fun BookSummary.readingStatus(): ReadingStatus = when {
    status == "on_hold" -> ReadingStatus.OnHold
    status == "dropped" -> ReadingStatus.Dropped
    finished -> ReadingStatus.Read
    (readingFraction ?: 0.0) > 0.0 -> ReadingStatus.Reading
    else -> ReadingStatus.Unread
}

/** The book as the list will show it once the server has accepted [wire]. */
internal fun BookSummary.withReadingStatus(wire: String): BookSummary = when (wire) {
    "read" -> copy(finished = true, status = "", readingFraction = 1.0)
    "reading" -> copy(finished = false, status = "", readingFraction = (readingFraction ?: 0.0).coerceAtLeast(0.001))
    "on_hold", "dropped" -> copy(finished = false, status = wire)
    else -> copy(finished = false, status = "", readingFraction = null)
}

internal fun readingStatusMessage(wire: String) = when (wire) {
    "read" -> "Marked as read."
    "reading" -> "Back in your reading list."
    "on_hold" -> "Put on hold. It stays out of Continue reading until you resume it."
    "dropped" -> "Marked as dropped. It stays out of Continue reading until you resume it."
    else -> "Marked as unread."
}

internal class ReadingStatusClient {
    fun set(credential: DeviceCredential, libraryId: String, bookId: String, status: String) {
        val path = "/api/android/v1/reading/${encode(libraryId)}/${encode(bookId)}/status"
        val connection = URI(credential.serverUrl + path).toURL().openConnection() as HttpURLConnection
        connection.requestMethod = "POST"
        connection.connectTimeout = 10_000
        connection.readTimeout = 20_000
        connection.doOutput = true
        connection.instanceFollowRedirects = false
        connection.setRequestProperty("Authorization", "Bearer ${credential.token}")
        connection.setRequestProperty("Content-Type", "application/json")
        try {
            connection.outputStream.use { it.write(JSONObject().put("status", status).toString().toByteArray()) }
            if (connection.responseCode !in 200..299) error("The server returned ${connection.responseCode}.")
        } finally { connection.disconnect() }
    }

    private fun encode(value: String) = URLEncoder.encode(value, Charsets.UTF_8.name()).replace("+", "%20")
}
