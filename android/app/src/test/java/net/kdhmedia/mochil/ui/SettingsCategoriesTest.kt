package net.kdhmedia.mochil.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SettingsCategoriesTest {
    private fun rowsIn(section: SettingsSection) =
        SettingsCategory.entries.filter { it.section == section }.map { it.label }

    @Test fun `the hub files its pages under three groups, in the order people need them`() {
        assertEquals(listOf("Look and feel", "Content", "This device"), SettingsSection.entries.map { it.title })
        assertEquals(listOf("Appearance", "Reading", "Playback"), rowsIn(SettingsSection.LookAndFeel))
        assertEquals(listOf("Libraries", "Sources", "Downloads"), rowsIn(SettingsSection.Content))
        assertEquals(listOf("Privacy"), rowsIn(SettingsSection.ThisDevice))
    }

    // The server is where you are connected and to what, and About is looked at once: neither is a peer of a group,
    // so the hub draws them as the top card and the footer row and every group row must belong to a group.
    @Test fun `the server card and the About footer sit outside the groups`() {
        assertEquals(SettingsCategory.Server, SettingsCategory.entries.first())
        assertEquals(SettingsCategory.About, SettingsCategory.entries.last())
        assertNull(SettingsCategory.Server.section)
        assertNull(SettingsCategory.About.section)
        SettingsCategory.entries.filter { it != SettingsCategory.Server && it != SettingsCategory.About }.forEach {
            assertTrue("${it.label} belongs to a group", it.section != null)
        }
    }

    @Test fun `every category says in one short line what is inside`() {
        SettingsCategory.entries.forEach {
            assertTrue("${it.label} has a description", it.description.isNotBlank())
            assertTrue("${it.label} description is one line (${it.description.length})", it.description.length <= 60)
            assertTrue("${it.label} description ends like a sentence", it.description.endsWith("."))
        }
    }

    @Test fun `every category has its own icon`() {
        assertEquals(SettingsCategory.entries.size, SettingsCategory.entries.map { it.iconId }.toSet().size)
    }

    @Test fun `a saved category is read back by name and an unknown or empty one means the hub`() {
        assertEquals(SettingsCategory.Playback, SettingsCategory.fromName("Playback"))
        assertEquals("a category from an older build", null, SettingsCategory.fromName("General"))
        assertNull(SettingsCategory.fromName(null))
        assertNull(SettingsCategory.fromName(""))
    }
}
