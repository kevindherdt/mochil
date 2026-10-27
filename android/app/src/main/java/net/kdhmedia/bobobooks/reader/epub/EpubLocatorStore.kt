package net.kdhmedia.bobobooks.reader.epub

import android.content.Context
import org.json.JSONObject
import org.readium.r2.shared.publication.Locator

internal interface EpubProgressStateStore {
    fun pending(publicationKey: String): Boolean
    fun markPending(publicationKey: String)
    fun markSynchronized(publicationKey: String, locator: Locator, revision: Long, nowMillis: Long = System.currentTimeMillis()): Long
    fun revision(publicationKey: String): Long
    fun saveRevision(publicationKey: String, revision: Long)
    fun lastSynchronizedAt(publicationKey: String): Long
}

class EpubLocatorStore(context: Context) : EpubProgressStateStore {
    private val preferences = context.getSharedPreferences("epub_reader_locations", Context.MODE_PRIVATE)

    fun load(publicationKey: String): Locator? =
        preferences.getString(publicationKey, null)?.let { encoded ->
            runCatching { Locator.fromJSON(JSONObject(encoded)) }.getOrNull()
        }

    fun save(publicationKey: String, locator: Locator) {
        val encoded = locator.toJSON().toString()
        preferences.edit().putString(publicationKey, encoded)
            .putBoolean(pendingKey(publicationKey), positionNeedsSynchronization(encoded, preferences.getString(synchronizedKey(publicationKey), null)))
            .apply()
    }

    fun saveNow(publicationKey: String, locator: Locator): Boolean {
        val encoded = locator.toJSON().toString()
        return preferences.edit().putString(publicationKey, encoded)
            .putBoolean(pendingKey(publicationKey), positionNeedsSynchronization(encoded, preferences.getString(synchronizedKey(publicationKey), null)))
            .commit()
    }

    override fun pending(publicationKey: String): Boolean = preferences.getBoolean(pendingKey(publicationKey), false)

    override fun markPending(publicationKey: String) {
        preferences.edit().putBoolean(pendingKey(publicationKey), true).apply()
    }

    override fun markSynchronized(publicationKey: String, locator: Locator, revision: Long, nowMillis: Long): Long {
        val encoded = locator.toJSON().toString()
        preferences.edit().putString(publicationKey, encoded).putString(synchronizedKey(publicationKey), encoded)
            .putLong("revision:$publicationKey", revision).putLong(synchronizedAtKey(publicationKey), nowMillis)
            .putBoolean(pendingKey(publicationKey), false).apply()
        return nowMillis
    }

    fun clear(publicationKey: String) {
        preferences.edit().remove(publicationKey).remove("revision:$publicationKey")
            .remove(pendingKey(publicationKey)).remove(synchronizedKey(publicationKey)).remove(synchronizedAtKey(publicationKey)).apply()
    }

    override fun revision(publicationKey: String): Long = preferences.getLong("revision:$publicationKey", 0)

    override fun saveRevision(publicationKey: String, revision: Long) {
        preferences.edit().putLong("revision:$publicationKey", revision).apply()
    }

    override fun lastSynchronizedAt(publicationKey: String): Long = preferences.getLong(synchronizedAtKey(publicationKey), 0)

    private fun pendingKey(publicationKey: String) = "pending:$publicationKey"
    private fun synchronizedKey(publicationKey: String) = "synchronized:$publicationKey"
    private fun synchronizedAtKey(publicationKey: String) = "synchronized_at:$publicationKey"
}

internal fun positionNeedsSynchronization(encoded: String, synchronized: String?): Boolean =
    synchronized == null || encoded != synchronized
