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
 * The Mochil server's stream is fetched with the device credential, scoped to the Mochil server's origin. A queue can
 * hold entries from another server too — a Jellyfin library — and that server authenticates with a header of its own,
 * so those are attached per request, by origin: a Jellyfin token never rides on a Mochil request, and a Mochil token
 * never reaches Jellyfin or a debrid host. Nothing is a factory default, because a default would ride on every origin.
 */
@OptIn(markerClass = [UnstableApi::class])
internal fun videoPlaybackDataSource(
    context: Context,
    entries: List<VideoPlaybackEntry>,
    credential: DeviceCredential?,
): DataSource.Factory {
    val httpSource = DefaultHttpDataSource.Factory()
    val originHeaders = videoPlaybackOriginHeaders(entries, credential)
    if (originHeaders.isEmpty()) return BoboMediaDataSourceFactory(context, httpSource)
    val scoped = ResolvingDataSource.Factory(httpSource, object : ResolvingDataSource.Resolver {
        override fun resolveDataSpec(dataSpec: DataSpec): DataSpec {
            val headers = originHeaders[videoPlaybackOrigin(dataSpec.uri.toString())] ?: return dataSpec
            return if (headers.isEmpty()) dataSpec else dataSpec.buildUpon().setHttpRequestHeaders(headers).build()
        }
    })
    return BoboMediaDataSourceFactory(context, scoped)
}

/**
 * The headers each origin may receive: the queue entries' own and fallback headers, plus the Mochil device bearer
 * only for the Mochil server's origin.
 */
internal fun videoPlaybackOriginHeaders(
    entries: List<VideoPlaybackEntry>,
    credential: DeviceCredential?,
): Map<String, Map<String, String>> {
    val scoped = LinkedHashMap(videoPlaybackHeadersByOrigin(entries))
    if (credential != null) {
        val origin = videoPlaybackOrigin(credential.serverUrl) ?: return scoped
        scoped[origin] = scoped[origin].orEmpty() + mapOf("Authorization" to "Bearer ${credential.token}")
    }
    return scoped
}
