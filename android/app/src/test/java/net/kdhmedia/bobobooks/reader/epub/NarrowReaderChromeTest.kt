package net.kdhmedia.bobobooks.reader.epub

import java.io.File
import org.junit.Assert.assertTrue
import org.junit.Test

class NarrowReaderChromeTest {
    private val chrome = File("src/main/java/net/kdhmedia/bobobooks/reader/epub/EpubReaderChrome.kt").readText()

    @Test fun settingsControlsCanWrapRatherThanSqueezeModeLabel() {
        val settings = chrome.substringAfter("AnimatedVisibility(settingsExpanded)").substringBefore("Hide progress bar")
        assertTrue("Settings controls need a wrapping layout", settings.contains("FlowRow("))
    }

    @Test fun navigationTabsCanScrollInsteadOfBreakingWords() {
        assertTrue("Navigation needs scrollable tabs", chrome.contains("PrimaryScrollableTabRow("))
    }
}
