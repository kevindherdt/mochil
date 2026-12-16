package net.kdhmedia.mochil.ui

import java.nio.file.Files
import java.nio.file.Paths
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The Jellyfin browse search fields on the phone and the television wrote every character straight back from the
 * asynchronously collected ViewModel state. A fast typist's next keystroke was applied to the older composed value and
 * the previous character was lost. Both fields now keep a local draft, as the other search shelves do.
 */
class TvBrowseSearchDraftSourceTest {
    private val tv = Files.readString(Paths.get("src/main/java/net/kdhmedia/mochil/ui/TvBrowseRows.kt"))
    private val phone = Files.readString(Paths.get("src/main/java/net/kdhmedia/mochil/ui/PosterRowsBrowse.kt"))

    @Test fun `the tv browse search field keeps a local draft`() {
        val field = tv.substringAfter("internal fun TvBrowseSearchField").substringBefore("@Composable\ninternal fun LazyListScope", missingDelimiterValue = tv)
        assertTrue("the TV field must hold its own draft", field.contains("var draft by remember"))
        assertTrue("the TV field must draw the draft", field.contains("value = draft"))
        assertFalse("the TV field must not draw the collected query", field.contains("value = query"))
        assertFalse("TV keystrokes must not race straight through onValueChange = onQuery", field.contains("onValueChange = onQuery"))
    }

    @Test fun `the phone Jellyfin search field keeps a local draft`() {
        val field = phone.substringAfter("if (searching) {").substringBefore("LazyColumn(", missingDelimiterValue = phone)
        assertTrue("the phone field must hold its own draft", field.contains("var draft by remember"))
        assertTrue("the phone field must draw the draft", field.contains("value = draft"))
        assertFalse("the phone field must not draw the collected query", field.contains("value = results.query"))
        assertFalse("phone keystrokes must not race straight through onValueChange = onSearch", field.contains("onValueChange = onSearch"))
    }
}
