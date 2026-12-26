package net.kdhmedia.mochil.catalogue

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class LibraryDirectoryCodecTest {
    @Test fun cacheRoundTripPreservesDisplayIdentity() {
        val libraries = listOf(
            LibrarySummary("books", "Books", "books", 324),
            LibrarySummary("light-novels", "Light Novels", "lightnovels", 5_149),
            LibrarySummary(
                "jellyfin-srv:conn:view-files", "TorBox", "tv", 105,
                jellyfinConnectionId = "conn",
                jellyfinConnectionName = "Living room",
                jellyfinInferredKind = true,
                jellyfinFavorite = false,
            ),
        )

        assertEquals(libraries, LibraryDirectoryCodec.decode(LibraryDirectoryCodec.encode(libraries)))
    }

    @Test fun malformedOrStructurallyInvalidCacheFailsClosed() {
        assertTrue(LibraryDirectoryCodec.decode("not json").isEmpty())
        assertTrue(LibraryDirectoryCodec.decode("""[{"id":"","name":"Missing identity"}]""").isEmpty())
        assertTrue(LibraryDirectoryCodec.decode("""[{"id":"books","name":""}]""").isEmpty())
    }

    @Test fun oldCachedPayloadsWithoutGroupingFieldsStillDecode() {
        val decoded = LibraryDirectoryCodec.decode("""[{"id":"books","name":"Books","kind":"books","count":2}]""")
        assertEquals(listOf(LibrarySummary("books", "Books", "books", 2)), decoded)
        assertNull(decoded.single().jellyfinConnectionId)
        assertNull(decoded.single().jellyfinConnectionName)
        assertNull(decoded.single().jellyfinInferredKind)
        assertNull(decoded.single().jellyfinFavorite)
    }
}
