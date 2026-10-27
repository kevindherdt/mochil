package net.kdhmedia.bobobooks.reader.epub

import android.os.Bundle
import android.app.AlertDialog
import android.view.View
import android.view.KeyEvent
import android.view.ActionMode
import android.widget.TextView
import androidx.activity.enableEdgeToEdge
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableDoubleStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.fragment.app.FragmentActivity
import androidx.fragment.app.commit
import androidx.lifecycle.lifecycleScope
import java.io.File
import kotlinx.coroutines.launch
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlin.coroutines.resume
import org.readium.r2.navigator.epub.EpubNavigatorFactory
import org.readium.r2.navigator.epub.EpubNavigatorFragment
import org.readium.r2.navigator.html.HtmlDecorationTemplates
import org.readium.r2.navigator.input.InputListener
import org.readium.r2.navigator.input.TapEvent
import org.readium.r2.shared.ExperimentalReadiumApi
import org.readium.r2.shared.publication.Publication
import org.readium.r2.shared.publication.Link
import org.readium.r2.shared.publication.Locator
import net.kdhmedia.bobobooks.ui.theme.AppPalette
import net.kdhmedia.bobobooks.ui.theme.AppThemePreferences
import net.kdhmedia.bobobooks.auth.DeviceCredentialStore
import net.kdhmedia.bobobooks.diagnostics.PerformanceDiagnostics
import net.kdhmedia.bobobooks.narration.NarrationClient
import net.kdhmedia.bobobooks.narration.NarrationController
import net.kdhmedia.bobobooks.narration.ReadAloud
import net.kdhmedia.bobobooks.readalong.ReadAlongClient
import net.kdhmedia.bobobooks.readalong.ReadAlongController
import net.kdhmedia.bobobooks.narration.NarrationPreferences

@OptIn(ExperimentalReadiumApi::class)
class EpubReaderActivity : FragmentActivity() {
    private var publication: Publication? = null
    private var chromeVisible by mutableStateOf(false)
    private var locatorObserver: EpubLocatorObserver? = null
    // Outlives the activity so a position can still reach the server as the reader closes.
    private val flushScope = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.SupervisorJob() + kotlinx.coroutines.Dispatchers.Main.immediate)
    private var progression by mutableDoubleStateOf(Double.NaN)
    private var readingStatistics by mutableStateOf(ReadingStatistics())
    private var readerPreferences by mutableStateOf(ReaderPreferences())
    private lateinit var fontRuntime: EpubFontRuntime
    private var navigator: EpubNavigatorFragment? = null
    private var narration by mutableStateOf<ReadAloud?>(null)
    private lateinit var narrationFollower: EpubNarrationFollower
    private var chapters by mutableStateOf(emptyList<EpubChapter>())
    private var searchState by mutableStateOf(EpubSearchState())
    private var bookmarks by mutableStateOf(emptyList<EpubBookmark>())
    private var currentLocator by mutableStateOf<Locator?>(null)
    private lateinit var locatorStore: EpubLocatorStore
    private lateinit var bookmarkStore: EpubBookmarkStore
    private lateinit var readingStatisticsStore: ReadingStatisticsStore
    private lateinit var annotationSession: EpubAnnotationSession
    private lateinit var selectionController: EpubSelectionActionController
    private lateinit var readerSurface: EpubReaderSurface
    private lateinit var publicationKey: String
    private val syncMessageState = mutableStateOf<String?>(null)
    private var syncMessage: String?
        get() = syncMessageState.value
        set(value) {
            syncMessageState.value = value
            if (::readerSurface.isInitialized) readerSurface.announce(value)
        }
    private var syncMessageIsError by mutableStateOf(false)
    private var readingSyncStatus by mutableStateOf(ReaderSyncStatus())
    private lateinit var progressCoordinator: EpubProgressCoordinator
    private val hardwarePreferences by lazy { net.kdhmedia.bobobooks.reader.ReaderHardwareNavigationPreferences(this) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(null)
        val file = validatedPublication() ?: return finish()
        val title = intent.getStringExtra(EXTRA_TITLE).orEmpty()
        publicationKey = intent.getStringExtra(EXTRA_PROGRESS_KEY).orEmpty()
        PerformanceDiagnostics.initialize(applicationContext)
        enableEdgeToEdge()
        val preferencesStore = EpubReaderPreferencesStore(this)
        fontRuntime = EpubFontRuntime(CustomFontStore(this))
        val storedReaderPreferences = preferencesStore.load()
        readerPreferences = fontRuntime.validated(storedReaderPreferences)
        applyReaderSystemBars(readerPreferences.showSystemStatusBar)
        if (readerPreferences != storedReaderPreferences) {
            preferencesStore.save(readerPreferences)
        }
        bookmarkStore = EpubBookmarkStore(this)
        readingStatisticsStore = ReadingStatisticsStore(this)
        readingStatistics = readingStatisticsStore.snapshot(publicationKey)
        bookmarks = bookmarkStore.list(publicationKey)
        annotationSession = EpubAnnotationSession(EpubAnnotationController(AnnotationStateStore(this), publicationKey))
        readerSurface = EpubReaderSurface(this)
        narrationFollower = EpubNarrationFollower({ navigator }, { publication }, { readerPreferences.theme }, lifecycle)
        selectionController = EpubSelectionActionController(
            scope = lifecycleScope,
            navigator = { navigator },
            publication = { publication },
            annotations = annotationSession,
            callbacks = EpubSelectionCallbacks(
                onDeleteRequested = ::deleteAnnotation,
                onMessage = { message, isError ->
                    syncMessage = message
                    syncMessageIsError = isError
                },
                onShowChrome = ::showChrome,
                onApplyDecorations = ::applyAnnotationDecorations,
                onSynchronize = ::synchronizeAnnotations,
            ),
        )

        // Back peels off the controls before it leaves the book.
        onBackPressedDispatcher.addCallback(this, object : androidx.activity.OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (chromeVisible) hideChrome() else finish()
            }
        })

        val einkProgress = AppThemePreferences(this).load().palette == AppPalette.EInk
        readerSurface.mount(
            progressContent = {
                if (readerPreferences.hasPersistentFooter && progression.isFinite()) {
                    EpubPersistentProgress(
                        progression = progression,
                        chapterCount = chapters.count { it.depth == 0 },
                        theme = readerPreferences.theme,
                        eink = einkProgress,
                        statistics = readingStatistics,
                        showProgressBar = readerPreferences.showProgressBar,
                        showChapterTimeRemaining = readerPreferences.showChapterTimeRemaining,
                        showBookTimeRemaining = readerPreferences.showBookTimeRemaining,
                    )
                }
            },
            chromeContent = {
                EpubReaderChrome(
                    visible = chromeVisible,
                    title = title,
                    progression = progression.takeIf(Double::isFinite),
                    readingStatistics = readingStatistics,
                    preferences = readerPreferences,
                    customFonts = fontRuntime.availableFonts(),
                    onPreferences = { updated ->
                        readerPreferences = updated
                        preferencesStore.save(updated)
                        applyReaderSystemBars(updated.showSystemStatusBar)
                        lifecycleScope.launch {
                            fontRuntime.apply(navigator, updated)
                            navigator?.submitPreferences(updated.toReadium(fontRuntime.family(updated)))
                            applyAnnotationDecorations()
                        }
                    },
                    chapters = chapters,
                    onChapter = { chapter ->
                        navigator?.go(chapter.link, animated = false)
                        hideChrome()
                    },
                    searchState = searchState,
                    onSearch = ::search,
                    onSearchResult = { locator ->
                        navigator?.go(locator, animated = false)
                        searchState = EpubSearchState()
                        hideChrome()
                    },
                    bookmarks = bookmarks,
                    annotations = annotationSession.state.visible,
                    annotationConflicts = annotationSession.state.conflicts.values.toList(),
                    currentBookmarked = currentLocator?.let { current -> bookmarks.any { it.locator.bookmarkIdentifier() == current.bookmarkIdentifier() } } == true,
                    onToggleBookmark = {
                        currentLocator?.let { bookmarks = bookmarkStore.toggle(publicationKey, it) }
                    },
                    onBookmark = { bookmark ->
                        navigator?.go(bookmark.locator, animated = false)
                        hideChrome()
                    },
                    onAnnotation = { annotation ->
                        annotation.readiumLocator()?.let { navigator?.go(it, animated = false) }
                        hideChrome()
                    },
                    onEditAnnotationNote = { annotation, note -> editAnnotationNote(annotation.id, note) },
                    onDeleteAnnotation = { annotation -> deleteAnnotation(annotation.id) },
                    onKeepLocalAnnotation = { conflict -> resolveAnnotationConflict(conflict.submitted.id, keepLocal = true) },
                    onUseRemoteAnnotation = { conflict -> resolveAnnotationConflict(conflict.submitted.id, keepLocal = false) },
                    annotationNotesAvailable = annotationSession.notesAvailable,
                    annotationNotesExporting = annotationSession.notesExporting,
                    onExportAnnotationNotes = ::exportAnnotationsToNotes,
                    readingSyncStatus = readingSyncStatus,
                    syncMessage = syncMessage,
                    syncMessageIsError = syncMessageIsError,
                    onDismiss = ::hideChrome,
                    onClose = ::finish,
                    narrationControls = {
                        narration?.takeIf { it.ui.available }?.let { reading ->
                            EpubNarrationControls(
                                ui = reading.ui,
                                onToggle = {
                                    val here = navigator?.currentLocator?.value ?: currentLocator
                                    reading.toggle(here?.href?.toString().orEmpty(), here?.locations?.progression ?: 0.0)
                                },
                                onVoice = reading::setVoice,
                                onSpeed = reading::setSpeed,
                                onSleep = reading::setSleep,
                                onStop = reading::stop,
                            )
                        }
                    },
                )
            },
        )

        lifecycleScope.launch {
            try {
                openPublication(file, publicationKey, readerSurface.containerId)
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Throwable) {
                showError("This EPUB encountered a reader error. Your saved position was kept.")
            }
        }
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) applyReaderSystemBars(readerPreferences.showSystemStatusBar)
    }

    private fun applyReaderSystemBars(showStatusBar: Boolean) {
        val controller = WindowCompat.getInsetsController(window, window.decorView)
        controller.systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        controller.hide(WindowInsetsCompat.Type.navigationBars())
        if (showStatusBar) controller.show(WindowInsetsCompat.Type.statusBars())
        else controller.hide(WindowInsetsCompat.Type.statusBars())
    }

    override fun onKeyDown(keyCode: Int, event: KeyEvent): Boolean {
        if (chromeVisible && net.kdhmedia.bobobooks.reader.isFocusKey(keyCode)) return super.onKeyDown(keyCode, event)
        if (!chromeVisible && net.kdhmedia.bobobooks.reader.opensReaderControls(keyCode)) {
            if (event.repeatCount == 0) {
                showChrome()
                readerSurface.focusChrome()
            }
            return true
        }
        val turn = net.kdhmedia.bobobooks.reader.readerPageTurn(keyCode, hardwarePreferences.volumeButtonsEnabled()) ?: return super.onKeyDown(keyCode, event)
        if (event.repeatCount == 0) lifecycleScope.launch {
            if (turn == net.kdhmedia.bobobooks.reader.ReaderPageTurn.Next) navigator?.goForward(animated = false)
            else navigator?.goBackward(animated = false)
        }
        return true
    }

    override fun onKeyUp(keyCode: Int, event: KeyEvent): Boolean =
        if (net.kdhmedia.bobobooks.reader.readerPageTurn(keyCode, hardwarePreferences.volumeButtonsEnabled()) != null) true else super.onKeyUp(keyCode, event)

    private suspend fun openPublication(file: File, publicationKey: String, containerId: Int) {
        annotationSession.load()
        val opened = when (val loaded = EpubPublicationLoader(this).open(file)) {
            is EpubPublicationLoadResult.Loaded -> loaded.publication
            is EpubPublicationLoadResult.Failed -> {
                showError(loaded.reason.userMessage)
                return
            }
        }
        publication = opened
        chapters = flattenChapters(opened.tableOfContents)
        locatorStore = EpubLocatorStore(this)
        val credential = DeviceCredentialStore(this).load()
        val libraryId = intent.getStringExtra(EXTRA_LIBRARY_ID).orEmpty()
        val bookId = intent.getStringExtra(EXTRA_BOOK_ID).orEmpty()
        annotationSession.bindRemote(credential, libraryId, bookId)
        val externalTitleId = intent.getStringExtra(EXTRA_EXTERNAL_TITLE_ID).orEmpty()
        progressCoordinator = EpubProgressCoordinator(locatorStore, publicationKey, credential, libraryId, bookId, externalTitleId)
        readingSyncStatus = progressCoordinator.initialStatus()
        setUpNarration(credential, libraryId, bookId, publicationKey)
        var initialLocator = locatorStore.load(publicationKey)
        if (initialLocator != null && opened.readingOrder.none { it.url() == initialLocator.href }) {
            initialLocator = null
            locatorStore.clear(publicationKey)
        }
        val initialProgress = progressCoordinator.resolveInitial(opened, initialLocator, ::confirmRemotePosition)
        initialLocator = initialProgress.locator
        applyProgressUpdate(initialProgress)
        progression = initialLocator?.locations?.totalProgression ?: Double.NaN
        supportFragmentManager.fragmentFactory = EpubNavigatorFactory(opened).createFragmentFactory(
            initialLocator = initialLocator,
            initialPreferences = readerPreferences.toReadium(fontRuntime.family(readerPreferences)),
            configuration = EpubNavigatorFragment.Configuration(
                decorationTemplates = HtmlDecorationTemplates.defaultTemplates(
                    alpha = 1.0,
                    experimentalPositioning = true,
                ),
            ),
        )
        supportFragmentManager.commit {
            replace(containerId, EpubNavigatorFragment::class.java, Bundle(), NAVIGATOR_TAG)
        }
        supportFragmentManager.executePendingTransactions()
        val epubNavigator = supportFragmentManager.findFragmentByTag(NAVIGATOR_TAG) as EpubNavigatorFragment
        navigator = epubNavigator
        currentLocator = initialLocator
        fontRuntime.apply(navigator, readerPreferences)
        annotationSession.repairStableLocators(opened)
        synchronizeAnnotations()
        applyAnnotationDecorations()
        epubNavigator.addInputListener(object : InputListener {
            override fun onTap(event: TapEvent): Boolean {
                showChrome()
                return false
            }
        })
        locatorObserver = EpubLocatorObserver(opened, epubNavigator, publicationKey, locatorStore, readingStatisticsStore, progressCoordinator)
        locatorObserver?.start(
            scope = lifecycleScope,
            lifecycleOwner = this,
            initialStatus = readingSyncStatus,
            callbacks = EpubLocatorCallbacks(
                onImmediate = { locator, status ->
                    currentLocator = locator
                    readingSyncStatus = status
                },
                onSettled = { updatedProgression, statistics ->
                    progression = updatedProgression
                    readingStatistics = statistics
                },
                onProgressUpdate = ::applyProgressUpdate,
                onResourceChanged = {
                    awaitNavigatorFrame(epubNavigator.publicationView)
                    awaitNavigatorFrame(epubNavigator.publicationView)
                    fontRuntime.apply(navigator, readerPreferences)
                    applyAnnotationDecorations()
                },
            ),
        )
    }

    /** Reading aloud is offered for books from the server when its narration module is on. */
    private fun setUpNarration(credential: net.kdhmedia.bobobooks.auth.DeviceCredential?, libraryId: String, bookId: String, progressKey: String) {
        if (credential == null || libraryId.isEmpty() || bookId.isEmpty()) return
        // The television reader is left exactly as it was.
        if (net.kdhmedia.bobobooks.isTelevisionUi(resources.configuration.uiMode, packageManager.hasSystemFeature(android.content.pm.PackageManager.FEATURE_LEANBACK))) return
        lifecycleScope.launch {
            val title = intent.getStringExtra(EXTRA_TITLE).orEmpty()
            // A book that carries its own recording (a Storyteller book) plays that; any other is read by the server's voice.
            val recording = runCatching { ReadAlongClient().overlay(credential, libraryId, bookId) }.getOrNull()
            if (recording != null) {
                narration = ReadAlongController(
                    context = this@EpubReaderActivity, preferences = NarrationPreferences(this@EpubReaderActivity),
                    credential = credential, overlay = recording, libraryId = libraryId, bookId = bookId,
                    progressKey = progressKey, bookTitle = title,
                    onClip = { clip -> lifecycleScope.launch { narrationFollower.show(clip) } },
                )
                return@launch
            }
            val status = runCatching { NarrationClient().status(credential) }.getOrNull() ?: return@launch
            val reading = NarrationController(
                context = this@EpubReaderActivity, preferences = NarrationPreferences(this@EpubReaderActivity),
                bookId = bookId, libraryId = libraryId, progressKey = progressKey, bookTitle = title,
                onPlace = { place -> lifecycleScope.launch { narrationFollower.show(place) } },
            )
            reading.connect(status)
            narration = reading
        }
    }

    private fun applyProgressUpdate(update: EpubProgressUpdate) {
        readingSyncStatus = update.status
        syncMessage = update.message
        syncMessageIsError = update.messageIsError
    }

    override fun onActionModeStarted(mode: ActionMode) {
        super.onActionModeStarted(mode)
        selectionController.onStarted(mode, readerSurface.chromeHasFocus())
    }

    override fun onActionModeFinished(mode: ActionMode) {
        super.onActionModeFinished(mode)
        selectionController.onFinished()
    }

    private fun deleteAnnotation(id: String) {
        val annotation = annotationSession.state.items[id] ?: return
        val excerpt = annotation.quote.ifBlank { annotation.note }.trim().take(100)
        AlertDialog.Builder(this)
            .setTitle("Remove highlight?")
            .setMessage(if (excerpt.isBlank()) "This removes the highlight from synchronized devices." else "“$excerpt”\n\nThis removes the highlight from synchronized devices.")
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Remove") { _, _ -> lifecycleScope.launch {
            val changed = annotationSession.delete(id)
            if (!changed) return@launch
            applyAnnotationDecorations()
            synchronizeAnnotations()
            } }
            .show()
    }

    private fun editAnnotationNote(id: String, note: String) {
        lifecycleScope.launch {
            val changed = annotationSession.editNote(id, note)
            if (!changed) return@launch
            synchronizeAnnotations()
        }
    }

    private fun resolveAnnotationConflict(id: String, keepLocal: Boolean) {
        lifecycleScope.launch {
            val result = annotationSession.resolveConflict(id, keepLocal)
            if (!result.changed) return@launch
            applyAnnotationDecorations()
            syncMessage = null
            syncMessageIsError = false
            if (result.synchronize) synchronizeAnnotations()
        }
    }

    private suspend fun applyAnnotationDecorations(): Boolean {
        val epubNavigator = navigator ?: return false
        val decorations = annotationSession.decorations(readerPreferences.theme)
        return runCatching {
            epubNavigator.applyDecorations(decorations, ANNOTATION_GROUP)
            true
        }.getOrElse {
            syncMessage = "The highlight was saved, but could not be drawn. Reopen the book to try again."
            syncMessageIsError = true
            false
        }
    }

    private fun synchronizeAnnotations() {
        val opened = publication ?: return
        if (!annotationSession.notesAvailable) return
        lifecycleScope.launch {
            try {
                val synchronized = annotationSession.synchronize(opened) ?: return@launch
                applyAnnotationDecorations()
                syncMessage = if (synchronized.conflicts.isEmpty()) null else "Some annotations changed on another device and need review."
                syncMessageIsError = false
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Throwable) {
                syncMessage = "Annotation sync is temporarily unavailable. Changes remain saved on this device."
                syncMessageIsError = true
            }
        }
    }

    private fun exportAnnotationsToNotes() {
        val opened = publication ?: return
        if (!annotationSession.notesAvailable || annotationSession.notesExporting) return
        lifecycleScope.launch {
            try {
                val export = annotationSession.exportToNotes(opened)
                if (export != null) {
                    applyAnnotationDecorations()
                    syncMessage = "Created Notes page “${export.page.take(120)}”."
                    syncMessageIsError = false
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Throwable) {
                syncMessage = annotationNotesFailureMessage(error)
                syncMessageIsError = true
            }
        }
    }

    private suspend fun confirmRemotePosition(position: ServerReadingPosition): Boolean = suspendCancellableCoroutine { continuation ->
        val dialog = AlertDialog.Builder(this)
            .setTitle("Newer reading position")
            .setMessage(readingPositionPromptMessage(position))
            .setPositiveButton("Go there") { _, _ -> if (continuation.isActive) continuation.resume(true) }
            .setNegativeButton("Keep this position") { _, _ -> if (continuation.isActive) continuation.resume(false) }
            .setOnCancelListener { if (continuation.isActive) continuation.resume(false) }
            .create()
        continuation.invokeOnCancellation { dialog.dismiss() }
        dialog.show()
    }

    private fun validatedPublication(): File? {
        val requested = intent.getStringExtra(EXTRA_PATH)?.let(::File)?.canonicalFile ?: return null
        val root = File(filesDir, "publications").canonicalFile
        return requested.takeIf { it.isFile && it.path.startsWith(root.path + File.separator) && it.extension.equals("epub", true) }
    }

    private fun showError(message: String) {
        setContentView(TextView(this).apply {
            text = message
            gravity = android.view.Gravity.CENTER
            setPadding(32, 32, 32, 32)
        })
    }

    private fun showChrome() {
        chromeVisible = true
        readerSurface.showChrome()
    }

    private fun hideChrome() {
        chromeVisible = false
        readerSurface.hideChrome()
    }

    private fun flattenChapters(links: List<Link>, depth: Int = 0): List<EpubChapter> = buildList {
        if (depth > 16) return@buildList
        links.forEach { link ->
            link.title?.takeIf(String::isNotBlank)?.let { add(EpubChapter(it, depth, link)) }
            addAll(flattenChapters(link.children, depth + 1))
        }
    }

    private fun search(query: String) {
        if (query.isBlank()) {
            searchState = EpubSearchState()
            return
        }
        val opened = publication ?: return
        if (searchState.searching) return
        searchState = EpubSearchState(searching = true, query = query.trim())
        lifecycleScope.launch {
            runCatching { EpubSearch.find(opened, query) }
                .onSuccess { searchState = EpubSearchState(query = query.trim(), results = it) }
                .onFailure { searchState = EpubSearchState(query = query.trim(), error = "Search could not be completed.") }
        }
    }

    override fun onResume() {
        super.onResume()
        narration?.currentPlace() // catches the page up with what was read while the screen was off
    }

    override fun onPause() {
        if (::locatorStore.isInitialized) navigator?.currentLocator?.value?.let { latest ->
            currentLocator = latest
            locatorStore.saveNow(publicationKey, latest)
            locatorObserver?.let { observer ->
                flushScope.launch { kotlinx.coroutines.withTimeoutOrNull(FLUSH_TIMEOUT_MILLIS) { runCatching { observer.flush(latest) } } }
            }
        }
        super.onPause()
    }

    override fun onDestroy() {
        // Closing the book ends reading aloud; a reader the system recreates leaves it running.
        if (isFinishing) narration?.stop()
        narration?.release()
        super.onDestroy()
        publication?.close()
    }

    companion object {
        const val EXTRA_PATH = "publication_path"
        const val EXTRA_TITLE = "publication_title"
        const val EXTRA_PROGRESS_KEY = "publication_progress_key"
        const val EXTRA_LIBRARY_ID = "library_id"
        const val EXTRA_EXTERNAL_TITLE_ID = "external_title_id"
        const val EXTRA_BOOK_ID = "book_id"
        private const val FLUSH_TIMEOUT_MILLIS = 8_000L
        private const val NAVIGATOR_TAG = "epub_navigator"
        private const val ANNOTATION_GROUP = "bobobooks-annotations"
    }
}
