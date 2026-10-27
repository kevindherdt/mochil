@file:android.annotation.SuppressLint("ApplySharedPref") // A completed publication is not exposed until its durable index is committed.
package net.kdhmedia.bobobooks.catalogue

import android.content.Context
import java.io.File
import org.json.JSONArray
import org.json.JSONObject

data class DownloadedPublication(
    val libraryId: String,
    val bookId: String,
    val title: String,
    val authors: String,
    val format: String,
    val mediaType: String,
    val path: String,
    val size: Long,
    val series: String = "",
    val seriesIndex: Double? = null,
    val language: String = "",
    val description: String = "",
    val externalUri: String? = null,
)

class PublicationDownloadStore(private val context: Context) {
    private val preferences = context.getSharedPreferences("publication_downloads", Context.MODE_PRIVATE)

    @Synchronized
    fun list(): List<DownloadedPublication> = decode().filter { File(it.path).isFile }.sortedBy { it.title.lowercase() }

    @Synchronized
    fun find(libraryId: String, bookId: String): DownloadedPublication? = decode().firstOrNull { it.libraryId == libraryId && it.bookId == bookId }

    @Synchronized
    fun record(book: BookSummary, file: File, externalUri: String? = null) {
        val previous = find(book.libraryId, book.id)
        val items = decode().filterNot { it.libraryId == book.libraryId && it.bookId == book.id } + DownloadedPublication(
            libraryId = book.libraryId,
            bookId = book.id,
            title = book.title,
            authors = book.authors.joinToString(),
            format = book.format,
            mediaType = book.mediaType,
            path = file.absolutePath,
            size = file.length(),
            series = book.series,
            seriesIndex = book.seriesIndex,
            language = book.language,
            description = book.description,
            externalUri = externalUri ?: previous?.externalUri,
        )
        save(items)
    }

    @Synchronized
    fun remove(item: DownloadedPublication): Boolean {
        val file = File(item.path)
        val removed = !file.exists() || file.delete()
        if (removed) {
            DownloadLocationStore(context).delete(item.externalUri)
            save(decode().filterNot { it.libraryId == item.libraryId && it.bookId == item.bookId })
        }
        return removed
    }

    private fun decode(): List<DownloadedPublication> = runCatching {
        val values = JSONArray(preferences.getString("items", "[]"))
        List(values.length()) { index ->
            values.getJSONObject(index).run {
                DownloadedPublication(
                    libraryId = getString("library_id"), bookId = getString("book_id"), title = getString("title"),
                    authors = optString("authors"), format = optString("format"), mediaType = optString("media_type"),
                    path = getString("path"), size = optLong("size"),
                    series = optString("series"),
                    seriesIndex = if (has("series_index") && !isNull("series_index")) getDouble("series_index") else null,
                    language = optString("language"), description = optString("description"),
                    externalUri = optString("external_uri").takeIf(String::isNotBlank),
                )
            }
        }
    }.getOrDefault(emptyList())

    private fun save(items: List<DownloadedPublication>) {
        val values = JSONArray()
        items.forEach { item ->
            values.put(JSONObject().apply {
                put("library_id", item.libraryId); put("book_id", item.bookId); put("title", item.title)
                put("authors", item.authors); put("format", item.format); put("media_type", item.mediaType)
                put("path", item.path); put("size", item.size)
                put("series", item.series); put("series_index", item.seriesIndex)
                put("language", item.language); put("description", item.description)
                put("external_uri", item.externalUri)
            })
        }
        preferences.edit().putString("items", values.toString()).commit()
    }
}

fun DownloadedPublication.asBookSummary() = BookSummary(
    id = bookId, libraryId = libraryId, title = title,
    authors = authors.split(',').map(String::trim).filter(String::isNotBlank),
    series = series, seriesIndex = seriesIndex, format = format, mediaType = mediaType,
    language = language, description = description, size = size,
)
