package net.kdhmedia.mochil.opds

import java.io.File
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * `state.value = state.value.copy(...)` reads, then writes: two coroutines on different dispatchers (an artwork
 * load and a page load, a progress callback and a failure) each wrote back a copy of a stale read and silently
 * dropped the other's change. `update { it.copy(...) }` is atomic. A source check, because the race needs real
 * concurrency to show; it keeps the pattern from returning.
 */
class ViewModelStateUpdateTest {
    @Test fun `no view model copies state through a read-then-write`() {
        val root = File("src/main/java/net/kdhmedia/mochil")
        val pattern = Regex("""\b(mutableState|mutable)\.value\s*=\s*(mutableState|state)\.value\.copy\(""")
        val offenders = root.walkTopDown().filter { it.isFile && it.extension == "kt" && pattern.containsMatchIn(it.readText()) }
            .map { it.relativeTo(root).path }.toList()
        assertTrue("read-copy-write on a state flow in: $offenders", offenders.isEmpty())
    }
}
