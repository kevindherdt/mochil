package net.kdhmedia.mochil.ui

import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import org.junit.Assert.assertEquals
import org.junit.Test

/** The server drops a kind of fact it does not know, so the one-line table has to read a line by what it says. */
class VersionFactsTest {
    private fun version(vararg details: String, height: Int = 0, sizeBytes: Long = 0) =
        VideoPlaybackVersion("v", "file.mkv", height, sizeBytes, details.toList())

    @Test fun fullFiveLineCopySplitsIntoColumns() {
        val facts = versionFacts(
            version("2160p · WEB-DL · HDR10", "TrueHD · Atmos · 7.1 · English · German", "Subtitles English", "12.4 GB · 48.0 Mb/s", "Torrentio · RD · GROUP"),
        )
        assertEquals("2160p", facts.resolution)
        assertEquals("WEB-DL HDR10", facts.picture)
        assertEquals("12.4 GB", facts.size)
        assertEquals(listOf("EN", "DE"), facts.languages)
        assertEquals("TrueHD Atmos 7.1", facts.sound)
        assertEquals("Torrentio · RD · GROUP", facts.source)
    }

    @Test fun missingLinesDoNotShiftTheColumns() {
        val facts = versionFacts(version("1080p", "Multi", "Indexer · Debrid"))
        assertEquals("1080p", facts.resolution)
        assertEquals(listOf("Multi"), facts.languages)
        assertEquals("Indexer · Debrid", facts.source)
        assertEquals("", facts.size)
    }

    @Test fun heightAndBytesFillInWhenDetailsAreSilent() {
        val facts = versionFacts(version(height = 720, sizeBytes = 900L * 1_048_576))
        assertEquals("720p", facts.resolution)
        assertEquals("900 MB", facts.size)
    }

    @Test fun nothingIsInventedForABareCopy() {
        assertEquals(VersionFacts(), versionFacts(version()))
    }
}
