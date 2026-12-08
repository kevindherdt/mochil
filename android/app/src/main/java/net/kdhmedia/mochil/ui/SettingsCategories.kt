package net.kdhmedia.mochil.ui

/**
 * The pages behind the Settings hub, in the order people look for them. [description] is the one muted line under the
 * name on the hub (web/src/features/settings/screens/SettingsScreen.tsx has the same shape); [iconId] is a Lucide glyph
 * from ui/kit/LucideIcons. Saved by name, so a renamed or dropped page reads back as "the hub" instead of crashing.
 */
/**
 * The three groups the hub files its pages under, in the order people need them: what the app looks and reads like,
 * where the books come from, and this phone's own housekeeping. The web's SettingsScreen has the same three (D3 in
 * docs/android-parity-plan.md). Server is not one of them: it is the card at the top, where you are connected and to
 * what, and About is the footer row — neither is a peer of these.
 */
internal enum class SettingsSection(val title: String) {
    LookAndFeel("Look and feel"),
    Content("Content"),
    ThisDevice("This device"),
}

internal enum class SettingsCategory(
    val label: String,
    val description: String,
    val iconId: String,
    /** null for the two rows drawn outside the groups: the server card and the About footer. */
    val section: SettingsSection?,
) {
    Server("Server", "Address, account and app updates.", "server", null),
    Appearance("Appearance", "Theme and light or dark mode.", "palette", SettingsSection.LookAndFeel),
    Reading("Reading", "Reader defaults, page turns, read aloud.", "book-open-text", SettingsSection.LookAndFeel),
    Playback("Playback", "Streaming quality, ReplayGain, subtitles.", "monitor-play", SettingsSection.LookAndFeel),
    Libraries("Libraries", "Which libraries this device shows.", "library-big", SettingsSection.Content),
    Sources("Sources", "Other catalogues: OPDS and WebDAV.", "cloud", SettingsSection.Content),
    Downloads("Downloads", "Where offline copies are kept.", "download", SettingsSection.Content),
    Privacy("Privacy", "Annotations, diagnostics, crash reports.", "shield-check", SettingsSection.ThisDevice),
    About("About", "Version and the notices this app owes.", "info", null);

    companion object {
        fun fromName(name: String?): SettingsCategory? = entries.firstOrNull { it.name == name }
    }
}
