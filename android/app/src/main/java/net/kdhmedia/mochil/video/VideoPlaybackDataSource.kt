package net.kdhmedia.mochil.video

import android.content.Context
import androidx.annotation.OptIn
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSource
import androidx.media3.datasource.DataSpec
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.datasource.ResolvingDataSource
import net.kdhmedia.mochil.auth.DeviceCredential
import net.kdhmedia.mochil.webdav.BoboMediaDataSourceFactory

/**
 * The data source a queue plays through.
 *
 * The Mochil server's stream is fetched with the device credential, which is one header for every request the player
 * makes. A queue can hold entries from another server too — a Jellyfin library — and that server authenticates with a
 * header of its own, so those are attached per request, by origin: a Jellyfin token never rides on a Mochil request,
 * and a Mochil token never reaches Jellyfin.
 */
@OptIn(markerClass = [UnstableApi::class])
internal fun videoPlaybackDataSource(
    context: Context,
    entries: List<VideoPlaybackEntry>,
    credential: DeviceCredential?,
): DataSource.Factory {
    val httpSource = DefaultHttpDataSource.Factory().apply {
        credential?.let { setDefaultRequestProperties(mapOf("Authorization" to "Bearer ${it.token}")) }
    }
    val originHeaders = videoPlaybackHeadersByOrigin(entries)
    if (originHeaders.isEmpty()) return BoboMediaDataSourceFactory(context, httpSource)
    val scoped = ResolvingDataSource.Factory(httpSource, object : ResolvingDataSource.Resolver {
        override fun resolveDataSpec(dataSpec: DataSpec): DataSpec {
            val headers = originHeaders[videoPlaybackOrigin(dataSpec.uri.toString())] ?: return dataSpec
            return if (headers.isEmpty()) dataSpec else dataSpec.buildUpon().setHttpRequestHeaders(headers).build()
        }
    })
    return BoboMediaDataSourceFactory(context, scoped)
}
