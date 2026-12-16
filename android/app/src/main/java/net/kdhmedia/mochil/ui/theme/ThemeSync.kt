package net.kdhmedia.mochil.ui.theme

import android.content.Context
import java.net.HttpURLConnection
import java.net.URI
import net.kdhmedia.mochil.auth.DeviceCredential
import net.kdhmedia.mochil.network.MAX_ERROR_RESPONSE_BYTES
import net.kdhmedia.mochil.network.readBoundedResponseText
import net.kdhmedia.mochil.network.reportIfExpiredDeviceSession
import org.json.JSONObject

/** What the server says the account's theme is. `modes` lets a client hide a light/dark control that means nothing. */
data class RemoteTheme(val palette: String, val mode: String, val modes: List<String>)

interface ThemeRemote {
    /** The account's theme, or null when it cannot be reached. Never throws. */
    suspend fun fetch(): RemoteTheme?

    /** True once the server has stored [palette]. A false answer means "send it again later". */
    suspend fun put(palette: String, mode: String): Boolean
}

/** The two facts that must outlive the process: a pick not yet delivered, and whether this install ever synced. */
interface ThemeSyncState {
    var pendingPalette: String?
    var everSynced: Boolean
}

class SharedPreferencesThemeSyncState(context: Context) : ThemeSyncState {
    private val preferences = context.getSharedPreferences("appearance_sync", Context.MODE_PRIVATE)
    override var pendingPalette: String?
        get() = preferences.getString("pending_palette", null)
        set(value) { preferences.edit().apply { if (value == null) remove("pending_palette") else putString("pending_palette", value) }.apply() }
    override var everSynced: Boolean
        get() = preferences.getBoolean("ever_synced", false)
        set(value) { preferences.edit().putBoolean("ever_synced", value).apply() }
}

/**
 * Keeps the palette of this phone and the account's palette the same (D1: only the palette travels; the mode stays on
 * the device so a phone can keep following its system's dark mode).
 *
 * The rules, in the order they matter:
 * 1. A pick that has not reached the server is sent first, and nothing the server says may overwrite it. Without this
 *    an offline pick would be undone by the next foreground fetch.
 * 2. The first sync of an install that already had a palette of its own sends that palette rather than adopting the
 *    account's (D2: a stored choice is never changed by an update).
 * 3. An e-ink device keeps its e-ink palette; a browser's choice must not turn a Boox into Dusk.
 * 4. A palette this build has no tokens for is ignored instead of silently becoming the default.
 */
class ThemeSync(
    private val remote: ThemeRemote,
    private val state: ThemeSyncState,
    private val hasOwnPalette: () -> Boolean,
) {
    /** The user picked [palette] in Appearance. It is applied locally already; this makes sure the server hears of it. */
    suspend fun picked(palette: AppPalette, mode: AppThemeMode) {
        state.pendingPalette = palette.id
        flush(mode)
    }

    /**
     * Brings the device in line with the account. [current] is read again after the network call, because the person
     * may have picked something while the fetch was in flight. Returns the palette to apply, or null for "leave it".
     */
    suspend fun reconcile(current: () -> AppThemeSelection, eInkDevice: Boolean): AppPalette? {
        val before = current()
        if (state.pendingPalette == null && !state.everSynced && hasOwnPalette()) state.pendingPalette = before.palette.id
        if (state.pendingPalette != null) {
            flush(before.mode)
            return null
        }
        val fetched = remote.fetch() ?: return null
        if (state.pendingPalette != null) return null
        val now = current()
        // A pick can be made and flushed while the fetch is in flight; its PUT clears pendingPalette. Treat any
        // local palette change since before the fetch as newer than the answer coming back.
        if (now.palette.id != before.palette.id) return null
        state.everSynced = true
        if (eInkDevice && now.palette.isEInk) return null
        val target = AppPalette.entries.firstOrNull { it.id == fetched.palette } ?: return null
        return target.takeIf { it.id != now.palette.id }
    }

    private suspend fun flush(mode: AppThemeMode) {
        val pending = state.pendingPalette ?: return
        val accepted = remote.put(pending, mode.serverMode(AppPalette.byId(pending)))
        // Clear only if nothing newer was picked while the request was out.
        if (accepted && state.pendingPalette == pending) {
            state.pendingPalette = null
            state.everSynced = true
        }
    }

    private fun AppThemeMode.serverMode(palette: AppPalette): String = when (this) {
        AppThemeMode.Light -> "light"
        AppThemeMode.Dark -> "dark"
        AppThemeMode.System -> if (palette.definesDark) "dark" else "light"
    }
}

/** `/api/android/v1/theme`, the device door onto the same store the browser uses. */
class HttpThemeRemote(private val credential: DeviceCredential) : ThemeRemote {
    override suspend fun fetch(): RemoteTheme? = runCatching {
        val body = JSONObject(call("GET", null))
        val modes = body.optJSONArray("modes")
        RemoteTheme(
            body.getString("palette"),
            body.optString("mode"),
            if (modes == null) emptyList() else List(modes.length()) { modes.getString(it) },
        )
    }.getOrNull()

    override suspend fun put(palette: String, mode: String): Boolean =
        runCatching { call("PUT", JSONObject().put("palette", palette).put("mode", mode)); true }.getOrDefault(false)

    private fun call(method: String, body: JSONObject?): String {
        val connection = URI(credential.serverUrl + "/api/android/v1/theme").toURL().openConnection() as HttpURLConnection
        connection.requestMethod = method
        connection.connectTimeout = 8_000
        connection.readTimeout = 10_000
        connection.instanceFollowRedirects = false
        connection.setRequestProperty("Authorization", "Bearer ${credential.token}")
        connection.setRequestProperty("Accept", "application/json")
        if (body != null) {
            connection.doOutput = true
            connection.setRequestProperty("Content-Type", "application/json")
            connection.outputStream.use { it.write(body.toString().toByteArray()) }
        }
        try {
            val status = connection.responseCode
            if (status !in 200..299) {
                reportIfExpiredDeviceSession(status)
                val detail = connection.errorStream?.use { it.readBoundedResponseText(MAX_ERROR_RESPONSE_BYTES) }?.trim().orEmpty()
                error(detail.take(120).ifBlank { "The server returned $status." })
            }
            return connection.inputStream?.use { it.readBoundedResponseText() }.orEmpty()
        } finally {
            connection.disconnect()
        }
    }
}
