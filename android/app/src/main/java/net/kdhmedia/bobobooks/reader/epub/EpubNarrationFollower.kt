package net.kdhmedia.bobobooks.reader.epub

import androidx.lifecycle.Lifecycle
import net.kdhmedia.bobobooks.narration.NarrationPlace
import net.kdhmedia.bobobooks.narration.NarrationPlan
import net.kdhmedia.bobobooks.readalong.ReadAlongClip
import org.readium.r2.navigator.Decoration
import org.readium.r2.navigator.epub.EpubNavigatorFragment
import org.readium.r2.navigator.preferences.Theme
import org.readium.r2.shared.ExperimentalReadiumApi
import org.readium.r2.shared.publication.Locator
import org.readium.r2.shared.publication.Publication

/** Draws the sentence being read aloud and keeps the page on it while the reader is on screen. */
@OptIn(ExperimentalReadiumApi::class)
internal class EpubNarrationFollower(
    private val navigator: () -> EpubNavigatorFragment?,
    private val publication: () -> Publication?,
    private val theme: () -> Theme,
    private val lifecycle: Lifecycle,
) {
    /** Marks and follows [place]; null clears the mark. */
    suspend fun show(place: NarrationPlace?) {
        val reader = navigator() ?: return
        if (place == null) {
            runCatching { reader.applyDecorations(emptyList(), GROUP) }
            return
        }
        val opened = publication() ?: return
        val wanted = NarrationPlan.normalizedHref(place.href)
        val link = opened.readingOrder.firstOrNull { NarrationPlan.normalizedHref(it.url().toString()) == wanted } ?: return
        val locator = opened.locatorFromLink(link)
            ?.copyWithLocations(progression = place.progression.coerceIn(0.0, 1.0))
            ?.copy(text = Locator.Text(place.before, place.text, place.after)) ?: return
        runCatching { reader.applyDecorations(listOf(Decoration(ID, locator, Decoration.Style.Highlight(tint(theme())))), GROUP) }
        // Only a reader that is on screen turns pages; a locked phone just plays.
        if (lifecycle.currentState.isAtLeast(Lifecycle.State.STARTED)) runCatching { reader.go(locator, animated = false) }
    }

    /** Marks and follows the element a recorded sentence belongs to; null clears the mark. [progression] is how far through its chapter it is. */
    suspend fun show(clip: ReadAlongClip?, progression: Double = 0.0) {
        val reader = navigator() ?: return
        if (clip == null) {
            runCatching { reader.applyDecorations(emptyList(), GROUP) }
            return
        }
        val opened = publication() ?: return
        val wanted = NarrationPlan.normalizedHref(clip.href)
        val link = opened.readingOrder.firstOrNull { NarrationPlan.normalizedHref(it.url().toString()) == wanted } ?: return
        // The element is found by its id; where the page cannot find it, the share of the chapter still lands near it.
        val selector = "[id=\"" + clip.id.replace("\\", "\\\\").replace("\"", "\\\"") + "\"]"
        val locator = opened.locatorFromLink(link)
            ?.copyWithLocations(fragments = listOf(clip.id), progression = progression.coerceIn(0.0, 1.0), otherLocations = mapOf("cssSelector" to selector))
            ?: return
        runCatching { reader.applyDecorations(listOf(Decoration(ID, locator, Decoration.Style.Highlight(tint(theme())))), GROUP) }
        // Only a reader that is on screen turns pages, and only when the sentence is not already on the page being read.
        if (lifecycle.currentState.isAtLeast(Lifecycle.State.STARTED) && !isOnPage(reader, link, clip.id)) runCatching { reader.go(locator, animated = false) }
    }

    /** The index in [ids] of the first element showing on the current page, or -1 when none is or the page cannot say. */
    suspend fun firstOnPage(ids: List<String>): Int {
        val reader = navigator() ?: return -1
        if (ids.isEmpty()) return -1
        val list = org.json.JSONArray(ids).toString()
        val script = "(function(ids){for(var i=0;i<ids.length;i++){var e=document.getElementById(ids[i]);if(!e)continue;" +
            "var r=e.getBoundingClientRect();if(r.right>0&&r.left<window.innerWidth&&r.bottom>0&&r.top<window.innerHeight)return i;}return -1;})($list)"
        return runCatching { reader.evaluateJavascript(script)?.trim()?.trim('"')?.toIntOrNull() }.getOrNull() ?: -1
    }

    private suspend fun isOnPage(reader: EpubNavigatorFragment, link: org.readium.r2.shared.publication.Link, id: String): Boolean {
        val shown = reader.currentLocator.value.href
        if (NarrationPlan.normalizedHref(shown.toString()) != NarrationPlan.normalizedHref(link.url().toString())) return false
        return firstOnPage(listOf(id)) == 0
    }

    private fun tint(theme: Theme): Int = when (theme) {
        Theme.DARK -> 0xFF7FA6D9.toInt()
        Theme.SEPIA -> 0xFFC9B27C.toInt()
        Theme.LIGHT -> 0xFFA8C8F0.toInt()
    }

    private companion object {
        const val GROUP = "bobobooks-narration"
        const val ID = "narration"
    }
}
