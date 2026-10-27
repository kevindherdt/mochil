package net.kdhmedia.bobobooks.external

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.json.JSONArray
import org.json.JSONObject

class ExternalLibraryRepositoryTest {
    @Test fun legacyUnownedRowsMigrateToLocalWithoutBecomingAccountPending() {
        val legacy = JSONArray().put(savedTitle("legacy", pending = true)).toString()
        val migrated = decodeExternalLibraryCache(legacy)
        assertEquals(listOf("legacy"), migrated.local.map(ExternalLibraryTitle::id))
        assertTrue(migrated.accountFor("new-device").isEmpty())
    }

    @Test fun accountMirrorIsOpaqueAndChangesWithPairedDevice() {
        val title = savedTitle("one").savedOpdsTitle()!!
        val alice = ExternalLibraryCacheState(local = listOf(title)).forAccount("alice-device", listOf(title.copy(pendingSync = true)))
        assertEquals(listOf("one"), alice.accountFor("alice-device").map(ExternalLibraryTitle::id))
        assertTrue(alice.accountFor("bob-device").isEmpty())
        assertFalse(encodeExternalLibraryCache(alice).contains("alice-device"))
        assertEquals(alice, decodeExternalLibraryCache(encodeExternalLibraryCache(alice)))
    }

    @Test fun savedPublicationDecoderAcceptsOnlyDeviceReadOpdsEntries() {
        val base = JSONObject().put("id", "one").put("provider_id", "opds").put("source_id", "catalogue")
            .put("remote_title_id", "urn:one").put("name", "One").put("execution_location", "device")
        assertNotNull(base.savedOpdsTitle())
        assertNull(JSONObject(base.toString()).put("provider_id", "plugin").savedOpdsTitle())
        assertNull(JSONObject(base.toString()).put("execution_location", "server").savedOpdsTitle())
    }

    @Test fun identityMatchesStableRemoteCoordinates() {
        val first = externalTitleId("opds", "42", "/publication/one")
        assertEquals(first, externalTitleId("opds", "42", "/publication/one"))
        assertNotEquals(first, externalTitleId("opds", "43", "/publication/one"))
        assertEquals(24, first.length)
    }

    @Test fun cachedLocalFieldsRehydrateSavedRows() {
        val local = ExternalLibraryTitle(
            id = "saved", providerId = "opds", sourceId = "source", remoteTitleId = "remote",
            name = "Manga", authors = emptyList(), artworkUrl = "https://images.example/cover.jpg",
            executionLocation = ExternalExecutionLocation.Device,
        )
        val remote = local.copy(artworkUrl = null)
        assertEquals(local.artworkUrl, mergeExternalTitle(remote, local).artworkUrl)
    }

    private fun savedTitle(id: String, pending: Boolean = false) = JSONObject()
        .put("id", id).put("provider_id", "opds").put("source_id", "catalogue")
        .put("remote_title_id", "urn:$id").put("name", id).put("authors", JSONArray())
        .put("execution_location", "device").put("pending_sync", pending)
}
