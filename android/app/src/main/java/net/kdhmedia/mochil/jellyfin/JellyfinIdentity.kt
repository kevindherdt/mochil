package net.kdhmedia.mochil.jellyfin

import android.content.Context
import java.util.UUID
import net.kdhmedia.mochil.BuildConfig

/**
 * The id this install presents to Jellyfin. Jellyfin ties an access token to a device id, so it must survive restarts
 * and be the same for every server; it is not a secret, which is why it lives in plain preferences.
 */
internal fun jellyfinDeviceId(context: Context): String {
    val prefs = context.getSharedPreferences("jellyfin-device", Context.MODE_PRIVATE)
    return prefs.getString("id", null) ?: UUID.randomUUID().toString().also { prefs.edit().putString("id", it).apply() }
}

internal fun jellyfinClientVersion(): String = BuildConfig.VERSION_NAME
