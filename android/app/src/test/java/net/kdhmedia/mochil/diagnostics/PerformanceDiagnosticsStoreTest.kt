package net.kdhmedia.mochil.diagnostics

import android.content.Context
import java.lang.reflect.Modifier
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class PerformanceDiagnosticsStoreTest {
    private fun resetCachedEvents() {
        val outer = PerformanceDiagnosticsStore::class.java
        runCatching {
            val field = outer.getDeclaredField("cachedEvents").apply { isAccessible = true }
            if (Modifier.isStatic(field.modifiers)) field.set(null, null)
        }
        runCatching {
            val companionClass = Class.forName("net.kdhmedia.mochil.diagnostics.PerformanceDiagnosticsStore\$Companion")
            val field = companionClass.getDeclaredField("cachedEvents").apply { isAccessible = true }
            if (Modifier.isStatic(field.modifiers)) field.set(null, null) else {
                val companionField = outer.getDeclaredField("Companion").apply { isAccessible = true }
                field.set(companionField.get(null), null)
            }
        }
    }

    @Test fun `persisted dynamic playback detail events remain pending after a restart`() {
        val context = RuntimeEnvironment.getApplication()
        resetCachedEvents()
        try {
            val event = JSONObject()
                .put("at", 1_700_000_000_000L)
                .put("kind", "playback")
                .put("name", "audio_http_500")
                .put("outcome", "error")
            context.getSharedPreferences("performance_diagnostics", Context.MODE_PRIVATE)
                .edit()
                .putString("events", JSONArray().put(event).toString())
                .commit()

            val store = PerformanceDiagnosticsStore(context)

            assertEquals(1, store.pendingCount())
            val batch = store.batch()
            assertNotNull(batch)
            assertEquals(1, batch?.eventCount)
        } finally {
            context.getSharedPreferences("performance_diagnostics", Context.MODE_PRIVATE).edit().clear().commit()
            resetCachedEvents()
        }
    }
}
