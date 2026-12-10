package net.kdhmedia.mochil.video

/**
 * Where the remote lands when the version list takes one step up or down.
 *
 * Two rules that are easy to get wrong and invisible until someone is holding a remote:
 * - a row that cannot play is stepped over, because focus landing on a notice row is a row nothing happens on;
 * - the ends do not wrap, so pressing down on the last copy stays on it instead of dropping the person back to the
 *   top of a ranking they were reading in order.
 *
 * Returns -1 when there is nothing to move to, so the caller can leave the key alone and let focus leave the list.
 */
internal fun movedVersionRow(playable: List<Boolean>, current: Int, step: Int): Int {
    if (step == 0) return -1
    val direction = if (step > 0) 1 else -1
    var index = current
    while (true) {
        index += direction
        if (index !in playable.indices) return -1
        if (playable[index]) return index
    }
}
