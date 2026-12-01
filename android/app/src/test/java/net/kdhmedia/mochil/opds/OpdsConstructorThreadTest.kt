package net.kdhmedia.mochil.opds

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** Reading saved connections decrypts them with the keystore; the constructor runs on the main thread. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class OpdsConstructorThreadTest {
    @Test fun `the saved connections are not read on the thread that builds the view model`() {
        val builder = Thread.currentThread()
        var readOn: Thread? = null
        val model = OpdsViewModel(RuntimeEnvironment.getApplication(), connections = { readOn = Thread.currentThread(); emptyList() })
        // The read happens on IO; give it a moment, draining the main looper so the result can land.
        val deadline = System.currentTimeMillis() + 5_000
        while (readOn == null && System.currentTimeMillis() < deadline) { Thread.sleep(10); org.robolectric.shadows.ShadowLooper.idleMainLooper() }
        assertFalse("the connection list was read on the main thread", readOn === builder)
        assertEquals(emptyList<OpdsConnection>(), model.state.value.connections)
    }
}
