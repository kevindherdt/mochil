package net.kdhmedia.mochil.opds

import android.content.SharedPreferences
import java.io.File
import java.io.IOException
import net.kdhmedia.mochil.catalogue.PublicationDownloadStore
import net.kdhmedia.mochil.source.SourceItem
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** recordOpdsDownload used to drop record()'s result, so the OPDS screen reported a download the index never saved. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class OpdsRecordFailureTest {
    private class FailingCommit(private val delegate: SharedPreferences) : SharedPreferences by delegate {
        override fun edit(): SharedPreferences.Editor = FailingEditor(delegate.edit())
        private class FailingEditor(private val inner: SharedPreferences.Editor) : SharedPreferences.Editor by inner {
            override fun putString(key: String?, value: String?): SharedPreferences.Editor { inner.putString(key, value); return this }
            override fun commit(): Boolean { inner.commit(); return false }
        }
    }

    @Test fun `a download the index would not take is reported as a failure`() {
        val context = RuntimeEnvironment.getApplication()
        val backing = context.getSharedPreferences("publication_downloads", android.content.Context.MODE_PRIVATE)
        val file = File(context.filesDir, "opds-fail.epub").apply { writeBytes(byteArrayOf(1, 2, 3)) }
        val item = SourceItem(id = "b1", libraryId = "opds:c", title = "T", artworkUrl = null, mediaType = "application/epub+zip", acquisitionUrl = "https://x.example/b1")
        try {
            recordOpdsDownload(context, "c", item, file, "epub", PublicationDownloadStore(context, FailingCommit(backing)))
            fail("a failed index write was reported as a successful download")
        } catch (error: IOException) {
            assertTrue(error.message.orEmpty().contains("offline library"))
        } finally { file.delete() }
    }
}
