package net.kdhmedia.bobobooks.ui

import android.view.KeyEvent

internal enum class TvLibraryDirection { Previous, Next }

internal enum class TvPublicationBackTarget { Collection, Series, Author, Home }

internal fun tvLibraryDirection(keyCode: Int): TvLibraryDirection? = when (keyCode) {
    KeyEvent.KEYCODE_BUTTON_L1,
    KeyEvent.KEYCODE_BUTTON_L2 -> TvLibraryDirection.Previous
    KeyEvent.KEYCODE_BUTTON_R1,
    KeyEvent.KEYCODE_BUTTON_R2 -> TvLibraryDirection.Next
    else -> null
}

internal fun adjacentLibraryIndex(currentIndex: Int, count: Int, direction: TvLibraryDirection): Int {
    if (count <= 1) return -1
    if (currentIndex !in 0 until count) {
        return when (direction) {
            TvLibraryDirection.Previous -> count - 1
            TvLibraryDirection.Next -> 0
        }
    }
    return when (direction) {
        TvLibraryDirection.Previous -> (currentIndex - 1 + count) % count
        TvLibraryDirection.Next -> (currentIndex + 1) % count
    }
}

/** Stable hierarchy identity used for focus recovery without reacting to filters or paging. */
internal fun tvHierarchyKey(vararg levels: String?): String = levels
    .joinToString("|") { value -> value.orEmpty().let { "${it.length}:$it" } }

/** Content replacement identity: switching shelves or hierarchy replaces every focus target. */
internal fun tvContentRouteKey(libraryId: String?, hierarchyKey: String): String =
    tvHierarchyKey(libraryId, hierarchyKey)

/** Recover only when a route had focused content and that content disappeared. */
internal fun shouldRecoverTvContentFocus(rememberedItem: String?, visibleItems: Set<String>): Boolean =
    !rememberedItem.isNullOrBlank() && rememberedItem !in visibleItems

internal fun tvPublicationBackTarget(
    hasCollection: Boolean,
    hasSeries: Boolean,
    hasAuthor: Boolean,
): TvPublicationBackTarget = when {
    hasCollection -> TvPublicationBackTarget.Collection
    hasSeries -> TvPublicationBackTarget.Series
    hasAuthor -> TvPublicationBackTarget.Author
    else -> TvPublicationBackTarget.Home
}

internal class TvNowPlayingFocusSession {
    private var presented = false
    private var queueWasVisible = false

    /**
     * Focus transport on entry and when Queue closes. Track transitions and
     * ordinary recompositions must never pull the remote away from its owner.
     */
    fun shouldFocusTransport(queueVisible: Boolean): Boolean {
        val shouldFocus = !queueVisible && (!presented || queueWasVisible)
        presented = true
        queueWasVisible = queueVisible
        return shouldFocus
    }
}

/** Both the on-screen and system Back follow the same queue-first hierarchy. */
internal fun navigateTvNowPlayingBack(queueVisible: Boolean, closeQueue: () -> Unit, onBack: () -> Unit) {
    if (queueVisible) closeQueue() else onBack()
}
