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

    /** Marks and follows the element a recorded sentence belongs to; null clears the mark. */
    suspend fun show(clip: ReadAlongClip?) {
        val reader = navigator() ?: return
        if (clip == null) {
            runCatching { reader.applyDecorations(emptyList(), GROUP) }
            return
        }
        val opened = publication() ?: return
        val wanted = NarrationPlan.normalizedHref(clip.href)
        val link = opened.readingOrder.firstOrNull { NarrationPlan.normalizedHref(it.url().toString()) == wanted } ?: return
        val selector = "[id=\"" + clip.id.replace("\\", "\\\\").replace("\"", "\\\"") + "\"]"
        val locator = opened.locatorFromLink(link)?.copyWithLocations(otherLocations = mapOf("cssSelector" to selector)) ?: return
        runCatching { reader.applyDecorations(listOf(Decoration(ID, locator, Decoration.Style.Highlight(tint(theme())))), GROUP) }
        if (lifecycle.currentState.isAtLeast(Lifecycle.State.STARTED)) runCatching { reader.go(locator, animated = false) }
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
