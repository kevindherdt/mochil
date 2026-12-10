package net.kdhmedia.mochil.ui

import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import java.util.Locale

/**
 * What one copy says about itself, split into the columns the version chooser aligns: the resolution that goes in the
 * pill, the picture tags beside it, the size, the languages as chips, the rest of the sound, and where it came from.
 *
 * The server sends [VideoPlaybackVersion.details] as one line per kind of fact and drops a kind it does not know, so a
 * line's position says nothing. Each line is therefore classified by what it contains, and a line that matches nothing
 * is treated as the source — the only kind that is free text. Nothing here reorders or filters the copies, and the
 * `details` themselves are untouched; this is only how one row is laid out on one line.
 */
internal data class VersionFacts(
    val resolution: String = "",
    val picture: String = "",
    val size: String = "",
    val languages: List<String> = emptyList(),
    val sound: String = "",
    val source: String = "",
)

private val ResolutionToken = Regex("^(\\d{3,4}p|4k|8k)$", RegexOption.IGNORE_CASE)
private val SizeLine = Regex("^(\\d+(?:\\.\\d+)?) (GB|MB|KB)\\b", RegexOption.IGNORE_CASE)
private val ChannelToken = Regex("^\\d\\.\\d$")

private val PictureWords = setOf(
    "web-dl", "webdl", "webrip", "bluray", "blu-ray", "bdrip", "brrip", "hdtv", "remux", "dvdrip", "hdr", "hdr10",
    "hdr10+", "dv", "dolby vision", "hevc", "x265", "x264", "h264", "h265", "av1", "10bit", "uhd", "sdr", "imax",
)

private val SoundWords = setOf(
    "dts", "dts-hd", "dts-hd ma", "dts-x", "dts:x", "aac", "ac3", "eac3", "dd", "dd+", "ddp", "flac", "opus", "mp3",
    "truehd", "atmos", "lpcm", "pcm", "dolby digital", "dolby digital plus",
)

private val LanguageCodes = setOf(
    "en", "de", "fr", "es", "it", "pt", "nl", "sv", "no", "da", "fi", "pl", "ru", "ja", "ko", "zh", "cs", "hu", "tr",
    "ar", "he", "el", "uk", "ro", "bg", "hr", "sr", "sk", "sl", "hi", "th", "vi", "id",
    "eng", "ger", "deu", "fra", "fre", "spa", "ita", "por", "nld", "dut", "rus", "jpn", "kor", "zho", "chi",
    "multi", "dual",
)

private val LanguageNames = mapOf(
    "english" to "EN", "german" to "DE", "french" to "FR", "spanish" to "ES", "italian" to "IT", "portuguese" to "PT",
    "dutch" to "NL", "japanese" to "JA", "korean" to "KO", "russian" to "RU", "chinese" to "ZH",
)

private val ThreeToTwo = mapOf(
    "eng" to "EN", "ger" to "DE", "deu" to "DE", "fra" to "FR", "fre" to "FR", "spa" to "ES", "ita" to "IT",
    "por" to "PT", "nld" to "NL", "dut" to "NL", "rus" to "RU", "jpn" to "JA", "kor" to "KO", "zho" to "ZH", "chi" to "ZH",
)

private fun String.tokens(): List<String> = split("·").map { it.trim() }.filter { it.isNotEmpty() }

private fun isPicture(token: String) = ResolutionToken.matches(token) || token.lowercase(Locale.ROOT) in PictureWords
private fun isSound(token: String) = ChannelToken.matches(token) || token.lowercase(Locale.ROOT) in SoundWords
private fun isLanguage(token: String): Boolean {
    val key = token.lowercase(Locale.ROOT)
    return key in LanguageCodes || key in LanguageNames
}

/** `multi` stays a word; a language is its two-letter code in capitals, so `eng`, `English` and `en` are one chip. */
private fun languageChip(token: String): String {
    val key = token.lowercase(Locale.ROOT)
    return when {
        key == "multi" -> "Multi"
        key == "dual" -> "Dual"
        key in LanguageNames -> LanguageNames.getValue(key)
        key in ThreeToTwo -> ThreeToTwo.getValue(key)
        else -> token.uppercase(Locale.ROOT)
    }
}

private fun byteLabel(bytes: Long): String = when {
    bytes >= 1L shl 30 -> String.format(Locale.US, "%.1f GB", bytes / 1_073_741_824.0)
    bytes >= 1L shl 20 -> String.format(Locale.US, "%.0f MB", bytes / 1_048_576.0)
    else -> String.format(Locale.US, "%.0f KB", bytes / 1024.0)
}

internal fun versionFacts(version: VideoPlaybackVersion): VersionFacts {
    var resolution = ""
    val picture = mutableListOf<String>()
    var size = ""
    val languages = LinkedHashSet<String>()
    val sound = mutableListOf<String>()
    val source = mutableListOf<String>()
    version.details.forEach { line ->
        val sizeMatch = SizeLine.find(line.trim())
        val tokens = line.tokens()
        when {
            line.trim().startsWith("Subtitles", ignoreCase = true) -> Unit
            sizeMatch != null -> if (size.isEmpty()) size = "${sizeMatch.groupValues[1]} ${sizeMatch.groupValues[2].uppercase(Locale.ROOT)}"
            tokens.any(::isPicture) -> tokens.forEach { token ->
                if (resolution.isEmpty() && ResolutionToken.matches(token)) {
                    resolution = if (token.endsWith("p", ignoreCase = true)) token.lowercase(Locale.ROOT) else token.uppercase(Locale.ROOT)
                } else picture += token
            }
            tokens.any { isSound(it) || isLanguage(it) } -> tokens.forEach { token ->
                if (isLanguage(token)) languages += languageChip(token) else sound += token
            }
            else -> source += tokens
        }
    }
    if (resolution.isEmpty() && version.height > 0) resolution = "${version.height}p"
    if (size.isEmpty() && version.sizeBytes > 0) size = byteLabel(version.sizeBytes)
    return VersionFacts(
        resolution = resolution,
        picture = picture.joinToString(" "),
        size = size,
        languages = languages.toList(),
        sound = sound.joinToString(" "),
        source = source.joinToString(" · "),
    )
}
