package net.kdhmedia.bobobooks.opds

import android.app.Application
import android.content.Intent
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import java.io.File
import java.net.HttpURLConnection
import java.net.URI
import java.nio.charset.StandardCharsets
import java.nio.file.StandardCopyOption
import java.util.Base64
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import net.kdhmedia.bobobooks.catalogue.PublicationOpener
import net.kdhmedia.bobobooks.catalogue.PublicationDownloadStore
import net.kdhmedia.bobobooks.catalogue.DownloadLocationStore
import net.kdhmedia.bobobooks.catalogue.BookSummary
import net.kdhmedia.bobobooks.offline.DownloadSpacePolicy
import net.kdhmedia.bobobooks.source.SourceItem
import net.kdhmedia.bobobooks.auth.DeviceCredentialStore
import net.kdhmedia.bobobooks.external.ExternalExecutionLocation
import net.kdhmedia.bobobooks.external.ExternalLibraryRepository
import net.kdhmedia.bobobooks.external.ExternalLibraryTitle
import net.kdhmedia.bobobooks.external.externalTitleId

data class OpdsState(
    val connections: List<OpdsConnection> = emptyList(),
    val selectedId: String? = null,
    val pageTitle: String = "",
    val currentUrl: String? = null,
    val items: List<SourceItem> = emptyList(),
    val backStack: List<String> = emptyList(),
    val nextUrl: String? = null,
    val searchAvailable: Boolean = false,
    val loading: Boolean = false,
    val openingIds: Set<String> = emptySet(),
    val savedTitleIds: Set<String> = emptySet(),
    val savingTitleIds: Set<String> = emptySet(),
    val artwork: Map<String, String> = emptyMap(),
    val message: String? = null,
)

class OpdsViewModel(application: Application) : AndroidViewModel(application) {
    private val store = OpdsConnectionStore(application)
    private val opener = PublicationOpener(application)
    private val credential = DeviceCredentialStore(application).load()
    private val externalLibrary = ExternalLibraryRepository(application)
    private val artworkRepository = OpdsArtworkRepository(application)
    private val loadingArtwork = mutableSetOf<String>()
    private val mutableState = MutableStateFlow(OpdsState(connections = store.list()))
    val state = mutableState.asStateFlow()

    init {
        mutableState.value.connections.firstOrNull()?.let { select(it.id) }
        viewModelScope.launch {
            val saved = externalLibrary.list(credential).mapTo(mutableSetOf(), ExternalLibraryTitle::id)
            mutableState.value = mutableState.value.copy(savedTitleIds = saved)
        }
    }

    fun add(name: String, url: String, username: String, password: String) {
        runCatching { store.put(name, url, username, password) }
            .onSuccess { connection ->
                mutableState.value = mutableState.value.copy(connections = store.list(), message = null)
                select(connection.id)
            }
            .onFailure { mutableState.value = mutableState.value.copy(message = it.message ?: "Could not save this OPDS catalogue.") }
    }

    fun update(connection: OpdsConnection, name: String, url: String, username: String, password: String) {
        runCatching { store.update(connection.id, name, url, username, password) }
            .onSuccess { updated ->
                mutableState.value = mutableState.value.copy(connections = store.list(), message = "${updated.name} updated.")
                select(updated.id)
            }
            .onFailure { mutableState.value = mutableState.value.copy(message = it.message ?: "Could not update this OPDS catalogue.") }
    }

    fun remove(connection: OpdsConnection) {
        runCatching { store.remove(connection.id) }
            .onSuccess { mutableState.value = OpdsState(connections = store.list(), message = "${connection.name} removed. Downloaded books are unchanged.") }
            .onFailure { mutableState.value = mutableState.value.copy(message = it.message ?: "Could not remove this OPDS catalogue.") }
    }

    fun select(id: String) = load(id, null, emptyList(), append = false)

    fun openFolder(item: SourceItem) {
        val target = item.navigationUrl ?: return
        val current = mutableState.value
        val currentUrl = current.currentUrl ?: selected()?.catalogueUrl ?: return
        load(current.selectedId ?: return, target, current.backStack + currentUrl, append = false)
    }

    fun back(): Boolean {
        val current = mutableState.value
        if (current.backStack.isEmpty()) return false
        load(current.selectedId ?: return false, current.backStack.last(), current.backStack.dropLast(1), append = false)
        return true
    }

    fun loadMore() {
        val current = mutableState.value
        load(current.selectedId ?: return, current.nextUrl ?: return, current.backStack, append = true)
    }

    fun search(query: String) {
        val connection = selected() ?: return
        if (query.isBlank()) return select(connection.id)
        load(connection.id, null, emptyList(), append = false, query = query.trim().take(200))
    }

    fun open(item: SourceItem) {
        val connection = selected() ?: return
        open(connection, item)
    }

    fun openSaved(title: ExternalLibraryTitle) {
        if (title.providerId != "opds" || title.localAcquisitionUrl.isNullOrBlank()) {
            mutableState.value = mutableState.value.copy(message = "This title must be opened from its source on this device.")
            return
        }
        val connection = store.list().firstOrNull { it.id == title.sourceId }
        if (connection == null) {
            mutableState.value = mutableState.value.copy(message = "Reconnect the OPDS catalogue that provides this title.")
            return
        }
        open(connection, SourceItem(title.remoteTitleId, "opds:${connection.id}", title.name, title.artworkUrl, title.authors, title.localMediaType, title.localAcquisitionUrl))
    }

    private fun open(connection: OpdsConnection, item: SourceItem) {
        val url = item.acquisitionUrl ?: return
        if (item.id in mutableState.value.openingIds) return
        mutableState.value = mutableState.value.copy(openingIds = mutableState.value.openingIds + item.id, message = null)
        viewModelScope.launch {
            runCatching { withContext(Dispatchers.IO) { download(connection, item, url) } }
                .onSuccess { file ->
                    val format = formatFor(item.mediaType, url)
                    val remoteID = item.id.ifBlank { item.acquisitionUrl.orEmpty() }
                    val externalID = externalTitleId("opds", connection.id, remoteID)
                    val intent = opener.prepareFile(file, item.mediaType, item.title, "opds:${connection.id}:$remoteID", format, externalID).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                    getApplication<Application>().startActivity(intent)
                    mutableState.value = mutableState.value.copy(openingIds = mutableState.value.openingIds - item.id)
                }
                .onFailure { failure -> mutableState.value = mutableState.value.copy(openingIds = mutableState.value.openingIds - item.id, message = failure.message ?: "Could not open this publication.") }
        }
    }

    fun toggleLibrary(item: SourceItem) {
        val connection = selected() ?: return
        val remoteID = item.id.ifBlank { item.acquisitionUrl.orEmpty() }
        val titleID = externalTitleId("opds", connection.id, remoteID)
        if (titleID in mutableState.value.savingTitleIds) return
        mutableState.value = mutableState.value.copy(savingTitleIds = mutableState.value.savingTitleIds + titleID, message = null)
        viewModelScope.launch {
            val saved = titleID in mutableState.value.savedTitleIds
            runCatching {
                if (saved) externalLibrary.remove(credential, titleID)
                else externalLibrary.put(credential, ExternalLibraryTitle(
                    titleID, "opds", connection.id, remoteID, item.title, item.authors, item.artworkUrl,
                    ExternalExecutionLocation.Device, localAcquisitionUrl = item.acquisitionUrl, localMediaType = item.mediaType,
                ))
            }.onSuccess {
                mutableState.value = mutableState.value.copy(
                    savedTitleIds = if (saved) mutableState.value.savedTitleIds - titleID else mutableState.value.savedTitleIds + titleID,
                    savingTitleIds = mutableState.value.savingTitleIds - titleID,
                    message = if (saved) "Removed ${item.title} from your library." else "Added ${item.title} to your library${if (credential == null) " on this device" else " and synchronized it"}.",
                )
            }.onFailure { failure -> mutableState.value = mutableState.value.copy(savingTitleIds = mutableState.value.savingTitleIds - titleID, message = failure.message ?: "Could not update your library.") }
        }
    }

    fun libraryTitleId(item: SourceItem): String? = selected()?.let { connection -> externalTitleId("opds", connection.id, item.id.ifBlank { item.acquisitionUrl.orEmpty() }) }

    fun requestArtwork(item: SourceItem) {
        val url = item.artworkUrl?.takeIf(String::isNotBlank) ?: return
        val connection = selected() ?: return
        if (url in mutableState.value.artwork || !loadingArtwork.add(url)) return
        viewModelScope.launch {
            runCatching { withContext(Dispatchers.IO) { artworkRepository.load(connection, url) } }
                .onSuccess { file -> mutableState.value = mutableState.value.copy(artwork = mutableState.value.artwork + (url to file.toURI().toString())) }
            loadingArtwork.remove(url)
        }
    }

    private fun load(id: String, url: String?, stack: List<String>, append: Boolean, query: String? = null) {
        val connection = store.list().firstOrNull { it.id == id } ?: return
        if (mutableState.value.loading) return
        mutableState.value = mutableState.value.copy(selectedId = id, loading = true, message = null)
        viewModelScope.launch {
            runCatching { withContext(Dispatchers.IO) { OpdsCatalogueSource(connection).let { source -> if (query == null) source.page(url) else source.searchPage(query, url) } } }
                .onSuccess { page -> mutableState.value = mutableState.value.copy(
                    pageTitle = page.title, items = if (append) (mutableState.value.items + page.items).distinctBy(SourceItem::id) else page.items,
                    currentUrl = if (append) mutableState.value.currentUrl else url ?: connection.catalogueUrl,
                    backStack = stack, nextUrl = page.nextUrl, searchAvailable = page.searchAvailable, loading = false,
                ) }
                .onFailure { failure -> mutableState.value = mutableState.value.copy(loading = false, message = failure.message ?: "Could not load this OPDS catalogue.") }
        }
    }

    private fun selected() = mutableState.value.selectedId?.let { id -> store.list().firstOrNull { it.id == id } }

    private fun download(connection: OpdsConnection, item: SourceItem, initialUrl: String): File {
        val origin = validatedHttps(connection.catalogueUrl)
        var current = validatedHttps(initialUrl)
        val cachedFormat = formatFor(item.mediaType, initialUrl)
        val cachedDirectory = File(getApplication<Application>().filesDir, "opds").apply { mkdirs() }
        val cachedTarget = File(cachedDirectory, "${item.id.hashCode().toUInt().toString(16)}.$cachedFormat")
        if (cachedTarget.isFile && cachedTarget.length() > 0) return recordDownload(connection, item, cachedTarget, cachedFormat)
        repeat(4) { redirect ->
            val request = current.toURL().openConnection() as HttpURLConnection
            request.instanceFollowRedirects = false; request.connectTimeout = 15_000; request.readTimeout = 60_000
            if (sameOpdsOrigin(origin, current) && connection.username.isNotBlank()) {
                val token = Base64.getEncoder().encodeToString("${connection.username}:${connection.password}".toByteArray(StandardCharsets.UTF_8))
                request.setRequestProperty("Authorization", "Basic $token")
            }
            try {
                if (request.responseCode in 300..399) {
                    require(redirect < 3) { "The publication returned too many redirects." }
                    current = validatedHttps(current.resolve(request.getHeaderField("Location") ?: error("The publication returned an invalid redirect.")).toString())
                    return@repeat
                }
                require(request.responseCode in 200..299) { "The publication server returned ${request.responseCode}." }
                val format = formatFor(item.mediaType, current.toString())
                val directory = cachedDirectory
                val target = File(directory, "${item.id.hashCode().toUInt().toString(16)}.$format")
                val temporary = File(directory, ".${target.name}.part")
                try {
                    DownloadSpacePolicy.requireCapacity(directory, request.contentLengthLong, MAX_PUBLICATION_BYTES)
                    request.inputStream.use { input -> temporary.outputStream().buffered().use { output -> DownloadSpacePolicy.copyBounded(input, output, directory, MAX_PUBLICATION_BYTES) } }
                    require(temporary.length() > 0) { "The downloaded publication is empty." }
                    runCatching { java.nio.file.Files.move(temporary.toPath(), target.toPath(), StandardCopyOption.ATOMIC_MOVE, StandardCopyOption.REPLACE_EXISTING) }
                        .recoverCatching { java.nio.file.Files.move(temporary.toPath(), target.toPath(), StandardCopyOption.REPLACE_EXISTING) }.getOrThrow()
                } finally { temporary.delete() }
                return recordDownload(connection, item, target, format)
            } finally { request.disconnect() }
        }
        error("The publication could not be downloaded.")
    }

    private fun recordDownload(connection: OpdsConnection, item: SourceItem, file: File, format: String): File {
        val libraryId = "opds:${connection.id}"
        val bookId = item.id.ifBlank { item.acquisitionUrl.orEmpty().hashCode().toUInt().toString(16) }
        val book = BookSummary(bookId, libraryId, item.title, item.authors, "", null, format, item.mediaType, "", "", file.length())
        val downloads = PublicationDownloadStore(getApplication())
        val previous = downloads.find(libraryId, bookId)
        val location = DownloadLocationStore(getApplication())
        val externalUri = if (location.shouldMirror(previous?.externalUri)) location.mirror(file, "${item.title}.$format", item.mediaType) else previous?.externalUri
        if (externalUri != null && externalUri != previous?.externalUri) location.delete(previous?.externalUri)
        downloads.record(book, file, externalUri)
        return file
    }
}

internal fun formatFor(mediaType: String, url: String): String = when (mediaType.substringBefore(';').lowercase()) {
    "application/epub+zip" -> "epub"
    "application/pdf" -> "pdf"
    "application/vnd.comicbook+zip", "application/x-cbz" -> "cbz"
    else -> URI(url).path.substringAfterLast('.', "bin").lowercase().takeIf { it.matches(Regex("[a-z0-9]{1,8}")) } ?: "bin"
}
private fun sameOpdsOrigin(left: URI, right: URI) = left.scheme.equals(right.scheme, true) && left.host.equals(right.host, true) && (if (left.port >= 0) left.port else 443) == (if (right.port >= 0) right.port else 443)
private const val MAX_PUBLICATION_BYTES = 8L * 1024 * 1024 * 1024
