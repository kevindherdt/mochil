package net.kdhmedia.mochil.readalong

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ReadAlongClipGapTest {
    private val overlay = ReadAlongOverlay.parse(
        JSONObject("""{"audio":["a.mp4"],"chapters":[{"href":"c.html","clips":[["s0",0,0.0,10.0],["s1",0,12.0,20.0]]}]}"""),
    )!!

    @Test fun aGapBetweenClipsClearsThePreviousSentenceOnce() {
        val emitted = mutableListOf<Pair<String?, Double>>()
        val remembered = mutableListOf<Int>()
        val tracker = ReadAlongClipTracker(
            overlay,
            onClip = { clip, progression -> emitted += clip?.id to progression },
            remember = { remembered += it },
        )

        tracker.update(0, 5.0)
        assertEquals(0, tracker.clip)
        assertEquals(listOf("s0" to 0.0), emitted)
        assertEquals(listOf(0), remembered)

        emitted.clear()
        tracker.update(0, 11.0)
        assertEquals("a gap must forget the previous clip", -1, tracker.clip)
        assertEquals("a gap must clear the reader's highlight", listOf<Pair<String?, Double>>(null to 0.0), emitted)

        emitted.clear()
        tracker.update(0, 11.5)
        assertTrue("staying in the gap must not emit repeatedly", emitted.isEmpty())

        tracker.update(0, 12.5)
        assertEquals(1, tracker.clip)
        assertEquals("s1", emitted.single().first)
    }
}
