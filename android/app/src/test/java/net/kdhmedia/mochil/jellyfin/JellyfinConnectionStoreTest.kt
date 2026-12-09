package net.kdhmedia.mochil.jellyfin

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

/**
 * The saved Jellyfin servers. Storage is faked here so the rules — upsert by id, a cap, and what a corrupted payload
 * means — are tested without the Android keystore.
 */
class JellyfinConnectionStoreTest {
    private class MemoryStore(var bytes: ByteArray? = null) : JellyfinPayloadStore {
        var failSave = false
        override fun save(plaintext: ByteArray): Boolean = if (failSave) false else { bytes = plaintext; true }
        override fun load(): ByteArray? = bytes
        override fun loadStrict(): ByteArray? = bytes
        override fun clear() { bytes = null }
    }

    private fun connection(id: String = "conn-1", token: String = "token-1", name: String = "host.example") =
        JellyfinConnection(id, name, "https://host.example", "user-1", "device-1", token, 1_700_000_000_000L)

    private fun store(payloads: MemoryStore = MemoryStore()) = JellyfinConnectionStore(payloads)

    @Test
    fun `a saved server comes back with every field intact`() {
        val payloads = MemoryStore()
        store(payloads).put(connection())

        val saved = store(payloads).list().single()
        assertEquals(connection(), saved)
        assertTrue(payloads.bytes!!.isNotEmpty())
    }

    @Test
    fun `saving the same server again replaces it instead of duplicating it`() {
        val payloads = MemoryStore()
        val store = store(payloads)
        store.put(connection(token = "old"))
        store.put(connection(token = "new"))

        assertEquals(listOf("new"), store.list().map { it.accessToken })
    }

    @Test
    fun `removing a server leaves the others`() {
        val store = store()
        store.put(connection(id = "a"))
        store.put(connection(id = "b"))
        store.remove("a")

        assertEquals(listOf("b"), store.list().map { it.id })
    }

    @Test
    fun `an unreadable payload reads as no servers rather than a crash`() {
        val store = store(MemoryStore(bytes = "not json".encodeToByteArray()))

        assertEquals(emptyList<JellyfinConnection>(), store.list())
    }

    @Test
    fun `an unreadable payload blocks a save instead of being overwritten`() {
        val store = store(MemoryStore(bytes = "not json".encodeToByteArray()))
        try {
            store.put(connection())
            fail("expected the save to be refused")
        } catch (_: IllegalStateException) {
        }
    }

    @Test
    fun `the store refuses to grow without a bound`() {
        val store = store()
        repeat(JellyfinConnectionStore.MAX_CONNECTIONS) { store.put(connection(id = "conn-$it")) }
        try {
            store.put(connection(id = "one-too-many"))
            fail("expected the cap to be enforced")
        } catch (_: IllegalArgumentException) {
        }
        assertEquals(JellyfinConnectionStore.MAX_CONNECTIONS, store.list().size)
    }

    @Test
    fun `a failed write is reported, not swallowed`() {
        val payloads = MemoryStore().apply { failSave = true }
        try {
            store(payloads).put(connection())
            fail("expected the failed write to surface")
        } catch (_: IllegalStateException) {
        }
    }

    @Test
    fun `the token is looked up by connection id`() {
        val store = store()
        store.put(connection(id = "a", token = "token-a"))
        store.put(connection(id = "b", token = "token-b"))

        assertEquals("token-b", store.token("b"))
        assertEquals(null, store.token("missing"))
    }
}
