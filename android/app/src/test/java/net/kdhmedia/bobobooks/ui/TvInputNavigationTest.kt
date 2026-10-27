package net.kdhmedia.bobobooks.ui

import android.view.KeyEvent
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import net.kdhmedia.bobobooks.catalogue.LibrarySummary
import net.kdhmedia.bobobooks.catalogue.LibraryState
import net.kdhmedia.bobobooks.catalogue.PublicationCollection
import net.kdhmedia.bobobooks.catalogue.PublicationGrouping
import net.kdhmedia.bobobooks.catalogue.BookSummary
import net.kdhmedia.bobobooks.audio.AudioTrack
import net.kdhmedia.bobobooks.audio.MusicState
import net.kdhmedia.bobobooks.podcast.PodcastState
import net.kdhmedia.bobobooks.video.VideoState

class TvInputNavigationTest {
    private fun source(name: String) = sequenceOf(
        File("src/main/java/net/kdhmedia/bobobooks/ui/$name"),
        File("app/src/main/java/net/kdhmedia/bobobooks/ui/$name"),
        File("android/app/src/main/java/net/kdhmedia/bobobooks/ui/$name"),
    ).first(File::isFile).readText()

    @Test fun shoulderButtonsCycleLibraries() {
        assertEquals(TvLibraryDirection.Previous, tvLibraryDirection(KeyEvent.KEYCODE_BUTTON_L1))
        assertEquals(TvLibraryDirection.Previous, tvLibraryDirection(KeyEvent.KEYCODE_BUTTON_L2))
        assertEquals(TvLibraryDirection.Next, tvLibraryDirection(KeyEvent.KEYCODE_BUTTON_R1))
        assertEquals(TvLibraryDirection.Next, tvLibraryDirection(KeyEvent.KEYCODE_BUTTON_R2))
        assertNull(tvLibraryDirection(KeyEvent.KEYCODE_MEDIA_NEXT))
    }

    @Test fun cyclingWrapsAndHandlesEmptyLibraries() {
        assertEquals(2, adjacentLibraryIndex(0, 3, TvLibraryDirection.Previous))
        assertEquals(0, adjacentLibraryIndex(2, 3, TvLibraryDirection.Next))
        assertEquals(-1, adjacentLibraryIndex(0, 0, TvLibraryDirection.Next))
        assertEquals(-1, adjacentLibraryIndex(0, 1, TvLibraryDirection.Next))
        assertEquals(-1, adjacentLibraryIndex(0, 1, TvLibraryDirection.Previous))
    }

    @Test fun cyclingStartsAtTheNearestEdgeWhenSelectionIsNoLongerVisible() {
        assertEquals(0, adjacentLibraryIndex(-1, 3, TvLibraryDirection.Next))
        assertEquals(2, adjacentLibraryIndex(-1, 3, TvLibraryDirection.Previous))
        assertEquals(0, adjacentLibraryIndex(7, 3, TvLibraryDirection.Next))
        assertEquals(2, adjacentLibraryIndex(7, 3, TvLibraryDirection.Previous))
    }

    @Test fun `home and library pass shoulder input through when no adjacent shelf exists`() {
        val home = source("TvHomeScreen.kt")
        val library = source("TvLibraryScreen.kt")

        assertTrue(home.contains("if (next < 0) return@onPreviewKeyEvent false"))
        assertTrue(library.contains("if (next < 0) return@onPreviewKeyEvent false"))
    }

    @Test fun homeReturnFocusFollowsTheLastEntryControl() {
        var focus = TvHomeEntryFocus.Library
        focus = focus.after(TvHomeFocusEvent.SettingsOpened)
        assertEquals(TvHomeEntryFocus.Settings, focus)

        focus = focus.after(TvHomeFocusEvent.SettingsFocused)
        assertEquals(TvHomeEntryFocus.Settings, focus)

        focus = focus.after(TvHomeFocusEvent.LibraryFocused)
        assertEquals(TvHomeEntryFocus.Library, focus)

        focus = focus.after(TvHomeFocusEvent.LibraryOpened)
        assertEquals(TvHomeEntryFocus.Library, focus)
    }

    @Test fun homeFocusFallsBackWhenTheSelectedLibraryWasHidden() {
        val visible = listOf(
            LibrarySummary(id = "books", name = "Books", kind = "books", count = 12),
            LibrarySummary(id = "music", name = "Music", kind = "music", count = 24),
        )

        assertEquals("music", tvHomeLibraryFocusId(visible, "music"))
        assertEquals("books", tvHomeLibraryFocusId(visible, "hidden-library"))
        assertEquals("books", tvHomeLibraryFocusId(visible, null))
        assertNull(tvHomeLibraryFocusId(emptyList(), "hidden-library"))
    }

    @Test fun homeFocusRestorationTracksLibrarySelectionButNotSettingsContent() {
        assertNotEquals(
            tvHomeEntryFocusKey(TvHomeEntryFocus.Library, "books"),
            tvHomeEntryFocusKey(TvHomeEntryFocus.Library, "music"),
        )
        assertEquals(
            tvHomeEntryFocusKey(TvHomeEntryFocus.Settings, "books"),
            tvHomeEntryFocusKey(TvHomeEntryFocus.Settings, "music"),
        )
    }

    @Test fun hierarchyFocusIdentityIsUnambiguousAndIgnoresNoOtherRouteState() {
        assertNotEquals(tvHierarchyKey("a:b", "c"), tvHierarchyKey("a", "b:c"))
        assertEquals(tvHierarchyKey("Artist", "Album"), tvHierarchyKey("Artist", "Album"))
    }

    @Test fun contentRouteIdentityChangesWhenTheLibraryChangesAtTheSameHierarchy() {
        val root = tvHierarchyKey(null, null, null)

        assertNotEquals(tvContentRouteKey("music", root), tvContentRouteKey("podcasts", root))
        assertEquals(tvContentRouteKey("music", root), tvContentRouteKey("music", root))
    }

    @Test fun nowPlayingFocusReturnsToTransportAfterClosingQueueWithoutFollowingTrackChanges() {
        val session = TvNowPlayingFocusSession()
        assertTrue(session.shouldFocusTransport(queueVisible = false))
        assertFalse(session.shouldFocusTransport(queueVisible = false))
        assertFalse(session.shouldFocusTransport(queueVisible = true))
        assertFalse(session.shouldFocusTransport(queueVisible = true))
        assertTrue(session.shouldFocusTransport(queueVisible = false))
        assertFalse(session.shouldFocusTransport(queueVisible = false))
    }

    @Test fun contentFocusRecoversOnlyWhenTheRememberedCardDisappears() {
        assertTrue(shouldRecoverTvContentFocus("video:old", setOf("video:new")))
        assertFalse(shouldRecoverTvContentFocus("video:current", setOf("video:current", "video:next")))
        assertFalse(shouldRecoverTvContentFocus(null, setOf("video:first")))
        assertFalse(shouldRecoverTvContentFocus("", emptySet()))
    }

    @Test fun `tv search remains compact and announces an active query`() {
        assertEquals("Search this library", tvSearchButtonLabel(""))
        assertEquals("Search this library", tvSearchButtonLabel("   "))
        assertEquals("Edit search: Paramore", tvSearchButtonLabel("  Paramore  "))
        assertEquals(93, tvSearchButtonLabel("a".repeat(100)).length)
    }

    @Test fun publicationBackClosesExactlyOneHierarchyLevelBeforeHome() {
        assertEquals(TvPublicationBackTarget.Collection, tvPublicationBackTarget(hasCollection = true, hasSeries = true, hasAuthor = true))
        assertEquals(TvPublicationBackTarget.Series, tvPublicationBackTarget(hasCollection = false, hasSeries = true, hasAuthor = true))
        assertEquals(TvPublicationBackTarget.Author, tvPublicationBackTarget(hasCollection = false, hasSeries = false, hasAuthor = true))
        assertEquals(TvPublicationBackTarget.Home, tvPublicationBackTarget(hasCollection = false, hasSeries = false, hasAuthor = false))
    }

    @Test fun `open collections are publication groups with their own focus route and books`() {
        val book = BookSummary(
            id = "book-1",
            libraryId = "books",
            title = "Book",
            authors = emptyList(),
            series = "",
            seriesIndex = null,
            format = "epub",
            mediaType = "application/epub+zip",
            language = "",
            description = "",
            size = 1,
        )
        val collection = PublicationCollection("later", "Read later", "books", 1, emptyList())
        val state = LibraryState(
            grouping = PublicationGrouping.Collections,
            selectedCollection = collection,
            books = emptyList(),
            seriesBooks = listOf(book),
        )

        assertTrue(tvPublicationInsideGroup(state))
        assertTrue(tvPublicationShowsBooks(state))
        assertEquals(listOf(book), tvPublicationBooks(state))
        assertEquals(setOf("book:book-1"), tvVisibleFocusKeys(state, MusicState(), VideoState(), PodcastState()))
        assertTrue(tvHasVisibleFocusKey("book:book-1", state, MusicState(), VideoState(), PodcastState()))
        assertFalse(tvHasVisibleFocusKey("book:missing", state, MusicState(), VideoState(), PodcastState()))
        assertFalse(tvHasVisibleFocusKey(null, state, MusicState(), VideoState(), PodcastState()))
        assertNotEquals(
            tvHierarchyKey(null, null, null),
            tvHierarchyKey(collection.id, null, null),
        )
    }

    @Test fun podcastCardsExposeBoundedResumeAndPlayedProgress() {
        val listening = AudioTrack(
            libraryId = "podcasts",
            id = "episode-1",
            title = "Episode",
            artist = "Show",
            album = "",
            durationSeconds = 1_000.0,
            mediaType = "audio/mpeg",
            resumePositionSeconds = 275.0,
        )
        assertEquals(.275f, tvPodcastProgress(listening).fraction, .0001f)
        assertFalse(tvPodcastProgress(listening).completed)
        assertEquals(1f, tvPodcastProgress(listening.copy(resumePositionSeconds = 2_000.0)).fraction, .0001f)
        assertTrue(tvPodcastProgress(listening.copy(finished = true)).completed)
    }
}
