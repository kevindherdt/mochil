package net.kdhmedia.mochil.jellyfin

import android.content.Context
import net.kdhmedia.mochil.catalogue.DeviceLibraryEvents
import net.kdhmedia.mochil.catalogue.LibrarySummary
import net.kdhmedia.mochil.video.VideoSection

/**
 * Keeps the rail's Jellyfin entries in step with the servers this device is signed in to.
 *
 * The rail is built from what is on disk, so this never blocks a screen: [refreshAll] is called while the shelf is
 * already drawn, and a server that is off the network keeps its last known libraries rather than vanishing.
 */
internal class JellyfinLibraryRegistry(
    context: Context,
    private val connections: JellyfinConnectionStore = JellyfinConnectionStore(context),
    private val client: JellyfinLibraryClient = JellyfinLibraryClient(),
    private val directory: JellyfinLibraryDirectory = JellyfinLibraryDirectory(context),
) {
    fun libraries(): List<LibrarySummary> = directory.libraries()

    /** Every server, one after another. Blocking network calls: run it off the main thread. */
    fun refreshAll() {
        connections.list().forEach(::refresh)
    }

    /** One server, after a fresh sign-in or from the settings row. Blocking. */
    fun refresh(connection: JellyfinConnection) {
        runCatching { client.views(connection) }
            .onSuccess { views ->
                directory.save(connection, views)
                directory.saveDropped(connection.id, jellyfinDroppedLibraries(views))
                // A screen that signs this server in is not the one drawing the rail: tell it the rows changed, or
                // they stay off the rail until the app is restarted.
                DeviceLibraryEvents.changed()
            }
    }

    /** The catalogs one connection last offered, for the screen that lists them as rows. */
    fun views(connectionId: String): List<JellyfinView> = directory.views(connectionId)

    /** The grouped rows that screen draws, from the last refresh — no network call on a screen's behalf. */
    fun sections(connectionId: String): List<VideoSection> = jellyfinVideoSections(connectionId, directory.views(connectionId))

    /** Libraries this server has that the app cannot show yet, from the last good refresh. */
    fun dropped(connectionId: String): Int = directory.dropped(connectionId)

    /** Signing out takes that server's libraries off the rail with it. */
    fun forget(connectionId: String) {
        directory.remove(connectionId)
        DeviceLibraryEvents.changed()
    }
}
