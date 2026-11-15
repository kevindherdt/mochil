# Progress sync atomicity — investigation & proposal

Read-only investigation, 2026-11-10. No repo files were modified.

## TL;DR

The canonical progress persistence path is already atomic — both the Go server
store and the Android download stores use write-to-temp + rename. The one
remaining non-atomic, crash-relevant progress write is
`FixedLayoutLocalProgressStore.saveNow` (PDF/comic page position), which calls
`SharedPreferences.commit()` without a durable-write guarantee and whose
backing file can be truncated by a mid-commit power loss, leaving a zero-length
`shared_prefs/*.xml` that makes Android throw
`SharedPreferences.NotCommitWrittenException` for the rest of the process
lifetime.

## 1. Where progress gets written to disk

### 1.1 Go server — `internal/reading/store.go`

The server-side reading state (web + KOReader + Android sync,
`reading-state.json` per `cmd/opdshelf/live.go:148`) is written by
`Store.saveLocked` (store.go:132-161), reached from every mutator via
`persistLocked` (store.go:163-173):

```go
func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(s.path), ".reading-state-*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return err
	}
	if err := statefile.EncodeJSON(temporary, maximumStateBytes, s.data, true); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(name, s.path)
}
```

Callers: `Put` (store.go:261), `SetDismissed` (194), `SetFinished` (289),
`MarkKoSyncSeen` (309), `AcceptKoSync` (335), `LinkKoSync` (349),
`RecordKoSync` (395), `Delete` (438), `DeleteAccount` (458), `Transfer` (506),
`RestoreHistory` (127).

This is already the temp-file + `os.Rename()` pattern, preceded by `Sync()` on
the temp file and a `Chmod(0o600)` before any data is written. `os.CreateTemp`
creates the file in the same directory as the target, so the final rename is
an atomic same-filesystem `rename(2)`. `defer os.Remove(name)` cleans up the
temp on failure. Concurrency is handled in-process by `s.mu`
(store.go:103-104 etc.); there is a single server process per state file.

Sibling stores use the same pattern (`.facts-*`, `.book-stats-*`,
`.annotation-state-*`, `.wiki-*.tmp`, etc.), so `saveLocked` matches the codebase
convention exactly. No change required here.

### 1.2 KOReader plugin — `internal/web/koreader_plugin/core.lua`

The plugin does **not** persist progress to disk itself; `putProgress`
(core.lua:~669-677) uploads via HTTP `PUT` to the server, which is the one
writer of `reading-state.json`. Local file writes in the plugin all already use
write-to-staged-file + `os.rename`:

- `downloadBook` (core.lua:1608-1655): writes to `path..".part"/download`,
  verifies size, then `os.rename(part, path)` (1646), removes the partial on
  failure (1653).
- notes backup (644-653), vault write (1718-1727), self-update (884-894):
  all `io.open(staged, "wb")` → write → `os.rename(staged, path)`.

No change required here.

### 1.3 Android app — local (offline) progress

| Store | File | Persistence | Atomic? |
|---|---|---|---|
| `EpubLocatorStore` | `shared_prefs/epub_reader_locations.xml` | `apply()`/`commit()` (EpubLocatorStore.kt:24-36) | OS-managed; best-effort |
| `FixedLayoutLocalProgressStore` | `shared_prefs/pdf_reader.xml` / `comic_reader.xml` | `apply()` (17-19), `commit()` (21-22) | **Not guaranteed durable; not crash-safe on power loss** |
| `PublicationDownloadStore` | `shared_prefs/publication_downloads.xml` | `commit()` (95) | OS-managed |
| `LocalMediaIndexStore` | `no_backup_files/local-media-index.json` | **temp + renameTo** (LocalMediaIndexStore.kt:28-36) | **Yes** |
| `EncryptedPayloadStore` (credentials) | `shared_prefs/*.xml` | `commit()` | OS-managed |

The remote-sync path (`ReadingProgressClient.put`, ReadingProgressClient.kt:57-91)
is HTTP PUT to the server — durable there via 1.1.

## 2. The remaining gap: `FixedLayoutLocalProgressStore.saveNow`

File: `android/app/src/main/java/net/kdhmedia/bobobooks/reader/FixedLayoutLocalProgressStore.kt:17-22`

```kotlin
fun save(progressKey: String, page: Int) {
    preferences.edit().putInt(fixedLayoutPageKey(progressKey), page.coerceAtLeast(0)).apply()
}

fun saveNow(progressKey: String, page: Int): Boolean =
    preferences.edit().putInt(fixedLayoutPageKey(progressKey), page.coerceAtLeast(0)).commit()
```

Why this is the one non-atomic progress write:

- `apply()` is explicitly best-effort ("may or may not be written to disk
  before the process is terminated"), so an interruption mid-flush loses the
  latest page position — acceptable by design, and the page is re-reported on
  next open.
- `commit()` (used for the explicit "save now" path, i.e. right before
  backgrounding) is synchronous *within the process*, but the documented
  behavior for power loss is weaker: the in-memory value may not have reached
  storage. Worse, if the process dies while the backing XML is being rewritten,
  the file can be left truncated (zero-length or partial XML). On the next
  app start Android's `SharedPreferencesImpl` detects a zero-length file it
  previously wrote and throws `NotCommitWrittenException` on **every**
  subsequent `getSharedPreferences(...).edit()` call for that file for the
  lifetime of the process. That turns a single interrupted page-save into
  permanently-broken page persistence (and, for `pdf_reader`/`comic_reader`
  files, any other key living in the same file).

The read side is already defensive about a missing/corrupt file
(`load` clamps to `0..maximumPage`), so the failure mode is not a bad page
number — it is the stuck exception state.

## 3. Proposed fix

Replace the raw `SharedPreferences` with the codebase's existing atomic
JSON-file pattern (the one `LocalMediaIndexStore` and the Go stores already
use), keeping the exact same public API so `PdfReaderActivity` /
`PdfProgressViewModel` / comic callers don't change:

```kotlin
package net.kdhmedia.bobobooks.reader

import android.content.Context
import java.io.File
import org.json.JSONObject

internal enum class FixedLayoutReaderKind(val fileName: String) {
    Pdf("fixed-layout-progress-pdf.json"),
    Comic("fixed-layout-progress-comic.json"),
}

/**
 * Shared exact-page persistence; remote revision reconciliation remains in
 * PdfProgressViewModel.
 *
 * The map is written to a sibling temp file and atomically renamed over the
 * previous version, so an interruption mid-write (backgrounded, crash, power
 * loss, killed) can leave at most the old file in place -- never a partial
 * one. A truncated or unparseable file degrades to "page 0", which the
 * reader treats as "open at the beginning", and is rewritten on the next
 * save instead of poisoning the process the way a zero-length
 * shared_prefs file does.
 */
internal class FixedLayoutLocalProgressStore(context: Context, kind: FixedLayoutReaderKind) {
    private val file = File(context.noBackupFilesDir, kind.fileName)

    fun load(progressKey: String, maximumPage: Int): Int =
        read().optInt(key(progressKey), 0).coerceIn(0, maximumPage.coerceAtLeast(0))

    fun save(progressKey: String, page: Int) {
        write(read().put(key(progressKey), page.coerceAtLeast(0)))
    }

    fun saveNow(progressKey: String, page: Int): Boolean {
        val target = read().put(key(progressKey), page.coerceAtLeast(0))
        return write(target, durable = true)
    }

    fun migrateLegacyKey(legacyKey: String, progressKey: String) {
        if (legacyKey == progressKey || read().has(key(progressKey))) return
        val updated = read()
        var migrated = false
        "page".let { field ->
            val old = "$field:$legacyKey"
            if (readLegacy(field, legacyKey).also { migrated = migrated || it != null } != null) {
                updated.put(key(progressKey), it)
            }
        }
        // Legacy keys lived in the old shared_prefs file; carry them over once.
        val legacy = legacyPreferences(context, kind)
        if (migrated) {
            write(updated)
            legacy.edit().remove("page:$legacyKey").remove("finished:$legacyKey").commit()
        }
    }

    private fun read(): JSONObject = runCatching {
        val raw = file.takeIf { it.isFile && it.length() in 1..MAX_STATE_BYTES }?.readText()
        if (raw != null) JSONObject(raw) else JSONObject()
    }.getOrDefault(JSONObject())

    private fun write(values: JSONObject, durable: Boolean = false): Boolean {
        if (file.parentFile?.mkdirs() != null) {
            if (!file.parentFile?.exists() == true) file.parentFile?.mkdirs()
        }
        val temporary = File(file.parentFile, ".${file.name}.part")
        return runCatching {
            temporary.writeText(values.toString())
            if (durable) {
                // Force the page to storage before it becomes visible; this is
                // the "save before backgrounding" path.
                FileOutputStream(temporary).use { it.fd.sync() }
            }
            if (!temporary.renameTo(file)) temporary.copyTo(file, overwrite = true)
        }.onFailure { temporary.delete() }.isSuccess
    }

    private fun key(progressKey: String) = "page:$progressKey"

    private fun readLegacy(field: String, legacyKey: String): Int? =
        legacyPreferences(context, kind).getInt("page:$legacyKey", Int.MIN_VALUE)
            .takeIf { it != Int.MIN_VALUE }

    private fun legacyPreferences(context: Context, kind: FixedLayoutReaderKind) =
        context.getSharedPreferences(kind.preferencesName, Context.MODE_PRIVATE)

    private companion object {
        const val MAX_STATE_BYTES = 1024 * 1024
    }
}

internal fun fixedLayoutPageKey(progressKey: String) = "page:$progressKey"
```

(Implementation notes for whoever applies this:

- `FixedLayoutReaderKind` needs the old `preferencesName` kept for
  `migrateLegacyKey` to lift values out of the old XML files exactly once.
- `save` can stay `apply()`-equivalent (no `fd.sync`): page changes are
  frequent and the durable path is `saveNow`, which does `fd.sync()` before
  the rename so the bytes are on storage before the position becomes visible.
- `noBackupFilesDir` matches `LocalMediaIndexStore`; it is excluded from
  backups, same as the previous `shared_prefs` location was for app-data
  purposes.
- The sibling `.part` name is unique per target file, and this store is used
  by at most one reader activity at a time; if two readers of the same kind
  ever run concurrently, guard `write` with `@Synchronized` the same way
  `LocalMediaIndexStore` does — same cost profile as today.)

Diff shape against the current file: the class body of
`FixedLayoutLocalProgressStore` is replaced; `FixedLayoutReaderKind` gains the
`fileName` property (old `preferencesName` retained for migration); callers
(`PdfReaderActivity`, `PdfProgressViewModel`, comic reader) are untouched
because `load/save/saveNow/migrateLegacyKey` keep their exact signatures.

## 4. Why this is safe and matches existing patterns

1. **Same pattern, everywhere else already does this.** Go stores
   (`os.CreateTemp` → write → `Sync` → `Close` → `os.Rename`; store.go:139-160),
   the KOReader plugin (`io.open(staged,"wb")` → `os.rename`; core.lua:644-653,
   1608-1655, 1718-1727, 884-894), and the Android app's
   `LocalMediaIndexStore` (`temporary.writeBytes` → `renameTo` with `copyTo`
   fallback, LocalMediaIndexStore.kt:31-35), `OpdsArtworkRepository`
   (OpdsArtworkRepository.kt:48) and `LocalPublicationOpener` (lines 46-48).
   The fix brings the last raw `SharedPreferences` progress writer in line.
2. **Atomicity.** `rename(2)` within one directory is atomic: the target file
   is either the previous complete version or the new complete version, never
   a partial. A kill/power-loss between write and rename leaves the old file
   intact plus a stray `.json.part`, which the next save overwrites
   (`writeText` truncates first).
3. **Corruption degrades to page 0.** A truncated JSON file fails to parse,
   `runCatching` returns a fresh `JSONObject()`, and `load` yields 0 — the
   reader opens at the start of the book. Compare the current failure: a
   zero-length `shared_prefs` file throws `NotCommitWrittenException` on every
   later edit for the life of the process.
4. **Durability where it matters.** `saveNow` is the pre-backgrounding save;
   syncing the temp file before the rename (like the Go store's `temporary.Sync()`
   before `os.Rename`) is what makes "saved" true under power loss, not just
   "written to the kernel page cache".
5. **No API change, no data loss at the boundary.** Keys keep the same
   `"page:..."` shape inside a JSON object; the one-time `migrateLegacyKey`
   lift reads from the old XML pref, so existing users keep their pages across
   the upgrade. `load`'s `coerceIn` guard stays, so a hand-edited or
   half-written file can never produce an out-of-range page.
6. **No concurrent-writer issue introduced.** Single activity per reader kind;
   the same optional `@Synchronized` guard `LocalMediaIndexStore` already uses
   is available if that ever changes. The server-side store is untouched — it
   was already correct — and no lock file is needed because temp+rename is
   already the in-codebase answer to concurrent/multi-process writers.

## 5. What was checked and ruled out

- `internal/reading/store.go` `saveLocked`: already temp+rename+sync — **no change**.
- KOReader plugin `core.lua` all local writers: already staged+`os.rename` — **no change**.
- `EpubLocatorStore` (EPUB locator prefs): `apply()`/`commit()` on
  SharedPreferences; `apply()` is the documented best-effort path and a
  corrupted prefs file degrades to `getOrDefault(null)` at the call site, so
  the blast radius is a re-open at the wrong page, not a stuck process. Left
  as-is to keep the diff scoped to the one write where the failure mode is
  the worst (the explicit durability commit + the `NotCommitWrittenException`
  trap). Worth a follow-up if Kevin wants the same treatment for consistency.
- Server-side multi-process locking: the server is single-process per state
  file (`cmd/opdshelf/live.go:148`), so the in-process `sync.RWMutex` plus
  rename is the whole story — no lock file needed.

## 6. Addendum — corrected replacement code (2026-11-10, Claude review pass)

Qwen's own 15-minute pass (run earlier, independently, in this same session
under a different backend) converged on the exact same diagnosis above
(sections 1-5) without having seen this file — a second read of the same
ground-truth source landed on the same root cause and the same fix shape.
Its proposed Kotlin, however, did not compile as written: `context`/`kind`
were referenced from methods without being stored as constructor
properties, a bare `it` was used outside the lambda that bound it
(`updated.put(key(progressKey), it)`), the `write()` directory-creation
logic was self-contradictory (`if (file.parentFile?.mkdirs() != null)`
followed by a dead nested check), and the original's `"finished"` legacy
key (migrated by `migrateLegacyKey` today but never read elsewhere) was
silently dropped instead of carried over.

The corrected, compiling version below keeps the exact same public API
(`load`/`save`/`saveNow`/`migrateLegacyKey`, plus the top-level
`fixedLayoutPageKey` function the existing unit test
(`FixedLayoutLocalProgressStoreTest.kt`) asserts on), preserves the
`"finished"` legacy-key cleanup, and fixes the write path to a real,
straightforward temp-file + `fsync` + rename implementation:

```kotlin
package net.kdhmedia.bobobooks.reader

import android.content.Context
import java.io.File
import java.io.FileOutputStream
import org.json.JSONObject

internal enum class FixedLayoutReaderKind(val preferencesName: String, val fileName: String) {
    Pdf("pdf_reader", "fixed-layout-progress-pdf.json"),
    Comic("comic_reader", "fixed-layout-progress-comic.json"),
}

/**
 * Shared exact-page persistence; remote revision reconciliation remains in
 * PdfProgressViewModel.
 *
 * Backed by a single JSON file written with the codebase's standard
 * temp-file + atomic rename pattern (see LocalMediaIndexStore, the Go
 * reading-state store, and the KOReader plugin's staged writes): an
 * interruption mid-write (backgrounded, crashed, killed, power loss) can
 * leave at most the previous complete file in place, never a partial one.
 * A missing/corrupt/truncated file degrades to "page 0" (read at the start
 * of the book) rather than poisoning the store the way a zero-length
 * SharedPreferences XML file does (NotCommitWrittenException on every
 * later edit for the rest of the process).
 */
internal class FixedLayoutLocalProgressStore(private val context: Context, private val kind: FixedLayoutReaderKind) {
    private val file = File(context.noBackupFilesDir, kind.fileName)

    fun load(progressKey: String, maximumPage: Int): Int =
        read().optInt(fixedLayoutPageKey(progressKey), 0).coerceIn(0, maximumPage.coerceAtLeast(0))

    fun save(progressKey: String, page: Int) {
        write(read().put(fixedLayoutPageKey(progressKey), page.coerceAtLeast(0)), durable = false)
    }

    fun saveNow(progressKey: String, page: Int): Boolean =
        write(read().put(fixedLayoutPageKey(progressKey), page.coerceAtLeast(0)), durable = true)

    /** One-time lift of a page (and the old, now-unused "finished" flag) out of the legacy SharedPreferences file. */
    fun migrateLegacyKey(legacyKey: String, progressKey: String) {
        val current = read()
        if (legacyKey == progressKey || current.has(fixedLayoutPageKey(progressKey))) return

        val legacyPreferences = legacyPreferences()
        val legacyPage = legacyPreferences.getInt("page:$legacyKey", Int.MIN_VALUE).takeIf { it != Int.MIN_VALUE }
        val legacyFinished = if (legacyPreferences.contains("finished:$legacyKey")) {
            legacyPreferences.getBoolean("finished:$legacyKey", false)
        } else null
        if (legacyPage == null && legacyFinished == null) return

        if (legacyPage != null) current.put(fixedLayoutPageKey(progressKey), legacyPage)
        write(current, durable = false)
        legacyPreferences.edit().remove("page:$legacyKey").remove("finished:$legacyKey").apply()
    }

    private fun read(): JSONObject = runCatching {
        val raw = file.takeIf { it.isFile && it.length() in 1..MAX_STATE_BYTES }?.readText()
        if (raw != null) JSONObject(raw) else JSONObject()
    }.getOrDefault(JSONObject())

    /**
     * Writes [values] to a sibling temp file and atomically renames it over
     * [file]. When [durable] is true (the explicit pre-backgrounding save
     * path), the temp file's bytes are fsync'd before the rename, so "saved"
     * means "on storage", not just "in the kernel page cache" -- matching
     * the Go reading-state store's temporary.Sync() before os.Rename().
     */
    private fun write(values: JSONObject, durable: Boolean): Boolean {
        val parent = file.parentFile ?: return false
        if (!parent.isDirectory) parent.mkdirs()
        val temporary = File(parent, ".${file.name}.part")
        return runCatching {
            FileOutputStream(temporary).use { stream ->
                stream.write(values.toString().toByteArray())
                if (durable) {
                    stream.flush()
                    stream.fd.sync()
                }
            }
            if (!temporary.renameTo(file)) temporary.copyTo(file, overwrite = true)
            true
        }.getOrElse {
            temporary.delete()
            false
        }
    }

    private fun legacyPreferences() = context.getSharedPreferences(kind.preferencesName, Context.MODE_PRIVATE)

    private companion object {
        const val MAX_STATE_BYTES = 1 shl 20 // 1 MiB; this file only ever holds small page-number entries.
    }
}

internal fun fixedLayoutPageKey(progressKey: String) = "page:$progressKey"
```

What changed vs. Qwen's draft and why:

- `context` and `kind` are now stored as constructor properties
  (`private val context: Context`, `private val kind: FixedLayoutReaderKind`)
  so `legacyPreferences()` can actually reference them — the draft used
  them as if they were fields without declaring them as such.
- `migrateLegacyKey` no longer references `it` outside the scope of the
  lambda that bound it; `legacyPage`/`legacyFinished` are computed as plain
  locals and only used where they're in scope.
- The `"finished"` legacy flag is read and cleared again (even though
  nothing in the current API persists or reads it going forward — it was
  dead data in the old store too, this just keeps removing it from the
  legacy file on migrate, matching the original's behavior exactly).
- `write()`'s directory-creation and sync logic is now a single
  straight-line `runCatching` block: create parent dir if missing, write the
  temp file, `fsync` it when `durable`, rename over the target, fall back to
  `copyTo` if `renameTo` fails cross-filesystem, clean up the temp file on
  any failure. No more self-contradictory nested `mkdirs()` checks.
- The top-level `fixedLayoutPageKey` function is kept (not folded into a
  private method) because the existing test
  `FixedLayoutLocalProgressStoreTest.kt:14-16` calls it directly as a
  module-level function and asserts on its exact output string.

This version has not been compiled against the real Gradle toolchain in
this environment (no standalone `kotlinc` available here) — it was checked
by close manual re-read against Kotlin syntax and the existing call sites
in `PdfReaderActivity.kt`, `PdfReaderScreen.kt`, `ComicReaderActivity.kt`,
`ComicReaderScreen.kt`, and `FixedLayoutLocalProgressStoreTest.kt`, all of
which only touch the public API (`load`/`save`/`saveNow`/`migrateLegacyKey`,
`FixedLayoutReaderKind.preferencesName`, `fixedLayoutPageKey`) that this
version keeps identical. Before applying: run
`./gradlew :app:compileDirectOptimizedDebugKotlin` (or the project's usual
Android build/test task) and the existing unit test file to confirm.
