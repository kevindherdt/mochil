package net.kdhmedia.bobobooks.video

import android.content.Context

enum class VideoLayout { Covers, List }

internal class VideoBrowsePreferences(context: Context) {
    private val values = context.getSharedPreferences("video_browse", Context.MODE_PRIVATE)

    fun layout(kind: String): VideoLayout = runCatching {
        VideoLayout.valueOf(values.getString("layout_${kind.lowercase()}", null).orEmpty())
    }.getOrDefault(VideoLayout.Covers)

    fun setLayout(kind: String, layout: VideoLayout) {
        values.edit().putString("layout_${kind.lowercase()}", layout.name).apply()
    }
}
