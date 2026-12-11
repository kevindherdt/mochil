package net.kdhmedia.mochil.video

import android.content.Context

/**
 * Which poster rows a person hid and the order they put the rest in, kept per Jellyfin connection.
 *
 * A connection is the profile here: it is one server signed in as one user, so two of them on one phone keep their own
 * rows. Nothing is stored until a person changes something, which is what makes "the server's order, nothing hidden"
 * the default rather than a saved value that could go stale.
 */
internal class BrowseRowPreferences(context: Context) {
    private val preferences = context.applicationContext.getSharedPreferences(FILE, Context.MODE_PRIVATE)

    fun read(connectionId: String): BrowseRowSettings = BrowseRowSettings(
        hidden = preferences.getStringSet(HIDDEN + connectionId, null)?.toSet().orEmpty(),
        order = preferences.getString(ORDER + connectionId, null)?.split(SEPARATOR)?.filter(String::isNotBlank).orEmpty(),
    )

    fun write(connectionId: String, settings: BrowseRowSettings) {
        preferences.edit()
            .putStringSet(HIDDEN + connectionId, settings.hidden.toSet())
            .putString(ORDER + connectionId, settings.order.joinToString(SEPARATOR))
            .apply()
    }

    private companion object {
        const val FILE = "browse_rows"
        const val HIDDEN = "hidden:"
        const val ORDER = "order:"

        // A library id is `jellyfin:{connection}:{view}`, so a colon cannot separate them; ids never hold a newline.
        const val SEPARATOR = "\n"
    }
}
