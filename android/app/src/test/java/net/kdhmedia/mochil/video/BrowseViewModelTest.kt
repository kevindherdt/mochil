package net.kdhmedia.mochil.video

import android.os.Looper
import java.time.Duration
import kotlinx.coroutines.runBlocking
import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.video.source.VideoSource
import net.kdhmedia.mochil.video.source.VideoSourceRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/**
 * What the poster page does on top of the row rules: a search that asks every catalog and groups what matched by
 * catalog, and a choice of rows that is kept per connection in the app's own preferences.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class BrowseViewModelTest {
    /** Two movie catalogs and one series catalog. Titles are searchable by substring, like a server's own search. */
    private open class FakeSource(private val titles: Map<String, List<String>>) : VideoSource {
        val queries = java.util.Collections.synchronizedList(mutableListOf<Pair<String, String>>())
        override val key = "jellyfin:abc"
        private fun item(library: String, title: String) = VideoItem("$library/$title", library, title, "", 0, 0, 0.0, "", "/s", "", 0.0, emptyList())

        override fun videos(libraryId: String, show: VideoShow?, season: Int?, query: String, offset: Int): VideoPage<VideoItem> {
            queries += libraryId to query
            if (libraryId.endsWith("broken")) error("down")
            return VideoPage(titles[libraryId].orEmpty().filter { it.contains(query, ignoreCase = true) }.map { item(libraryId, it) }, null)
        }

        override fun shows(libraryId: String, query: String, offset: Int): VideoPage<VideoShow> {
            queries += libraryId to query
            return VideoPage(
                titles[libraryId].orEmpty().filter { it.contains(query, ignoreCase = true) }.map { VideoShow(it, it, it, 1, listOf(1), "") },
                null,
            )
        }

        override fun details(libraryId: String, show: String?, itemId: String?) = VideoTitleDetails()
        override fun continueWatching(libraryId: String): List<VideoItem> = emptyList()
        override fun dismissContinueWatching(item: VideoItem) = Unit
        override fun setWatched(item: VideoItem, watched: Boolean) = Unit
        override fun artworkUrl(path: String) = path
        override val artworkAuthorization: String? = null
        override fun streamUrl(item: VideoItem, quality: PlaybackQuality) = ""
        override fun fallbackUrl(item: VideoItem, quality: PlaybackQuality) = ""
    }

    private val popular = VideoCatalog("jellyfin:abc:popular", "Popular", "movies", 3)
    private val recent = VideoCatalog("jellyfin:abc:recent", "Recently Added", "movies", 3)
    private val shows = VideoCatalog("jellyfin:abc:shows", "Shows", "tvshows", 3)
    private val broken = VideoCatalog("jellyfin:abc:broken", "Broken", "movies", 3)
    private val empty = VideoCatalog("jellyfin:abc:empty", "Nothing", "movies", 3)

    private fun viewModel(source: FakeSource) = BrowseViewModel(
        RuntimeEnvironment.getApplication(),
        VideoSourceRegistry({ null }, otherSource = { source }),
    ).also { it.useConnection("abc") }

    private fun settle(vm: BrowseViewModel, until: () -> Boolean) {
        val deadline = System.nanoTime() + Duration.ofSeconds(5).toNanos()
        while (!until() && System.nanoTime() < deadline) {
            shadowOf(Looper.getMainLooper()).idleFor(Duration.ofMillis(400))
            Thread.sleep(10)
        }
    }

    private val library = mapOf(
        popular.libraryId to listOf("Heat", "Ronin"),
        recent.libraryId to listOf("Heat 2", "Alien"),
        shows.libraryId to listOf("Heated Rivalry", "Dark"),
        empty.libraryId to listOf("Zzz"),
    )

    @Test fun `a search groups matches by catalog, drops catalogs with none or that failed, and keeps catalog order`() {
        val source = FakeSource(library)
        val vm = viewModel(source)

        vm.search("heat", listOf(popular, broken, empty, recent, shows), setOf(shows.libraryId))
        settle(vm) { !vm.search.value.searching && vm.search.value.groups.isNotEmpty() }

        val groups = vm.search.value.groups
        assertEquals(listOf("Popular", "Recently Added", "Shows"), groups.map { it.catalog.name })
        assertEquals(listOf("Heat"), groups[0].items.map { it.title })
        assertEquals(listOf("Heat 2"), groups[1].items.map { it.title })
        assertEquals(listOf("Heated Rivalry"), groups[2].shows.map { it.name })
        assertFalse(vm.search.value.searching)
    }

    @Test fun `every catalog is asked with the query`() {
        val source = FakeSource(library)
        val vm = viewModel(source)

        vm.search("  heat ", listOf(popular, recent, shows), setOf(shows.libraryId))
        settle(vm) { source.queries.size >= 3 }

        assertEquals(setOf(popular.libraryId, recent.libraryId, shows.libraryId), source.queries.map { it.first }.toSet())
        assertTrue(source.queries.all { it.second == "heat" })
    }

    @Test fun `a one letter query asks nothing and clears the groups`() {
        val source = FakeSource(library)
        val vm = viewModel(source)

        vm.search("h", listOf(popular), emptySet())
        shadowOf(Looper.getMainLooper()).idleFor(Duration.ofSeconds(1))

        assertTrue(source.queries.isEmpty())
        assertEquals(BrowseSearchState(query = "h"), vm.search.value)
    }

    @Test fun `a newer query replaces the one still waiting`() {
        val source = FakeSource(library)
        val vm = viewModel(source)

        vm.search("ali", listOf(recent), emptySet())
        vm.search("alien", listOf(recent), emptySet())
        settle(vm) { vm.search.value.groups.isNotEmpty() }

        assertEquals(listOf("alien"), source.queries.map { it.second }.distinct())
    }

    @Test fun `hiding and moving rows is kept per connection and survives a new view model`() {
        val first = viewModel(FakeSource(library))
        first.toggleRow(recent)
        first.moveRow(listOf(popular, recent, shows), shows, -2)

        val again = viewModel(FakeSource(library))
        assertEquals(setOf(recent.libraryId), again.settings.value.hidden)
        assertEquals(listOf(shows, popular, recent).map { it.libraryId }, again.settings.value.order)

        again.useConnection("another")
        assertEquals(BrowseRowSettings(), again.settings.value)
    }

    @Test fun `nothing is stored until the person changes something`() {
        val vm = viewModel(FakeSource(library))

        assertEquals(BrowseRowSettings(), vm.settings.value)
        assertEquals(BrowseRowSettings(), BrowseRowPreferences(RuntimeEnvironment.getApplication()).read("untouched"))
    }

    @Test fun `a row that fails is cached as Failed and retried on the next requestRow`() = runBlocking {
        val source = object : FakeSource(library) {
            var failNext = true
            override fun videos(libraryId: String, show: VideoShow?, season: Int?, query: String, offset: Int): VideoPage<VideoItem> {
                if (failNext && libraryId == broken.libraryId) {
                    failNext = false
                    error("down")
                }
                return super.videos(libraryId, show, season, query, offset)
            }
        }
        val vm = viewModel(source)

        vm.requestRow(broken, false)
        settle(vm) { vm.rows.value[browseRowKey(broken, false)] === BrowseRowLoad.Failed }

        vm.requestRow(broken, false)
        settle(vm) { vm.rows.value[browseRowKey(broken, false)] is BrowseRowLoad.Ready }
    }
}
