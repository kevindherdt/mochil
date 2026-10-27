package net.kdhmedia.bobobooks.narration

import android.content.Context

/** The voice and speed the reader last used, kept on this device. */
class NarrationPreferences(context: Context) {
    private val preferences = context.getSharedPreferences("narration", Context.MODE_PRIVATE)

    fun voice(): String = preferences.getString("voice", "").orEmpty()
    fun saveVoice(id: String) = preferences.edit().putString("voice", id).apply()

    fun speed(): Float = preferences.getFloat("speed", 1f).takeIf { it in narrationSpeeds } ?: 1f
    fun saveSpeed(speed: Float) = preferences.edit().putFloat("speed", speed).apply()
}
