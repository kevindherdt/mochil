package ingest

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Naming presets decide where an imported book lands in the managed library.
const (
	NamingDefault = "default" // Author/Series/Series - Vol 1 - Title.ext
	NamingCalibre = "calibre" // Author/Title/Title - Author.ext, one book per folder as Calibre keeps them
	NamingKavita  = "kavita"  // Series/Series - Vol 01.ext, side stories flat as Series - Side Story - Title.ext
)

func ValidNamingPreset(preset string) bool {
	switch preset {
	case "", NamingDefault, NamingCalibre, NamingKavita:
		return true
	}
	return false
}

const sideStoryMarker = " (Side Story)"

// pathPart makes one safe folder or file name: no separators, no control characters, no leading or trailing dots or spaces.
func pathPart(value string) string {
	value = strings.Map(func(character rune) rune {
		if character == '/' || character == '\\' || character == ':' || character == '*' || character == '?' || character == '"' || character == '<' || character == '>' || character == '|' || character < 32 {
			return '-'
		}
		return character
	}, strings.TrimSpace(value))
	return truncatePart(strings.Trim(strings.Join(strings.Fields(value), " "), " .-"))
}

// maximumPathComponentBytes is the filesystem's own limit (NAME_MAX on Linux). A title is capped at 4 MiB
// by the EPUB reader and nothing truncated it here, so a long dc:title produced a target that preview and
// plan both accepted and `os.Link` then refused with ENAMETOOLONG — after the batch had already copied
// every file into the staging folder, so the whole thing rolled back for a name.
const maximumPathComponentBytes = 255

// truncatePart cuts a name to the filesystem limit without splitting a UTF-8 sequence, and leaves room for
// the extension the caller appends afterwards. The room is reserved even when the name is under the limit:
// a 251-byte component is inside NAME_MAX on its own and 255 after ".pdf", so the target was invalid while
// every check inside the function looked satisfied.
func truncatePart(value string) string {
	const reserved = 8 // room for "-123.pdf" style suffixes and an ellipsis
	limit := maximumPathComponentBytes - reserved
	if len(value) <= limit {
		return value
	}
	return strings.TrimRight(cutUTF8(value, limit), " .-")
}

func cutUTF8(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(value) <= limit {
		return value
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut]
}

// namedComponent builds one filename from a prefix, stem, suffix and extension, then truncates the
// result to NAME_MAX once. Truncating the stem alone before adding a year, track number, volume or
// episode prefix let those affixes push the final component over the filesystem limit.
func namedComponent(prefix, stem, suffix, extension string) string {
	if len(prefix)+len(stem)+len(suffix)+len(extension) <= maximumPathComponentBytes {
		return prefix + stem + suffix + extension
	}
	if len(extension) >= maximumPathComponentBytes {
		return cutUTF8(prefix+stem+suffix+extension, maximumPathComponentBytes)
	}
	budget := maximumPathComponentBytes - len(suffix) - len(extension)
	if budget < 0 {
		budget = 0
	}
	prefixText, stemText := prefix, stem
	if len(prefixText) > budget {
		stemShare := 0
		if stemText != "" && budget > 0 {
			stemShare = budget / 2
			if stemShare < 1 {
				stemShare = 1
			}
			if stemShare > len(stemText) {
				stemShare = len(stemText)
			}
		}
		prefixText = strings.TrimRight(cutUTF8(prefixText, budget-stemShare), " .-")
	}
	stemLimit := budget - len(prefixText)
	if stemLimit < 0 {
		stemLimit = 0
	}
	if len(stemText) > stemLimit {
		stemText = strings.TrimRight(cutUTF8(stemText, stemLimit), " .-")
	}
	result := prefixText + stemText + suffix + extension
	if len(result) > maximumPathComponentBytes {
		base := strings.TrimRight(cutUTF8(prefixText+stemText+suffix, maximumPathComponentBytes-len(extension)), " .-")
		result = base + extension
	}
	return result
}

// paddedVolume writes a volume number with a two-digit whole part: 3 becomes 03 and 1.5 becomes 01.5.
// sensibleVolume reports whether an index can be a volume number at all. Without it a client-supplied 1e20 became
// "Vol -9223372036854775808" (and a negative index "Vol -3"), silently producing an absurd destination the screen showed as
// valid.
func sensibleVolume(index float64) bool {
	return !math.IsNaN(index) && !math.IsInf(index, 0) && index > 0 && index < 10000
}

func paddedVolume(index float64) string {
	whole := math.Floor(index)
	text := fmt.Sprintf("%02d", int(whole))
	if fraction := index - whole; fraction > 1e-9 {
		text += strings.TrimPrefix(strconv.FormatFloat(fraction, 'f', -1, 64), "0")
	}
	return text
}

// TargetFor is the managed-library path for a publication under a preset. It returns false when the proposal says too
// little to name the book (no title), so the caller can send it to review instead of inventing a name.
func TargetFor(preset, source string, proposal Proposal) (string, bool) {
	if proposal.Kind != Publication {
		return suggestedTarget(source, proposal), true
	}
	if preset == "" || preset == NamingDefault {
		return suggestedTarget(source, proposal), true
	}
	extension := strings.ToLower(filepath.Ext(source))
	title := strings.TrimSpace(proposal.Title)
	sideStory := strings.HasSuffix(title, sideStoryMarker)
	title = strings.TrimSpace(strings.TrimSuffix(title, sideStoryMarker))
	if pathPart(title) == "" {
		return "", false
	}
	author := ""
	if len(proposal.Authors) > 0 {
		author = pathPart(proposal.Authors[0])
	}
	series := pathPart(proposal.Series)
	switch preset {
	case NamingCalibre:
		if author == "" {
			author = "Unknown"
		}
		name := pathPart(title)
		if author != "Unknown" {
			name += " - " + author
		}
		return strings.Join([]string{author, pathPart(title), pathPart(name) + extension}, "/"), true
	case NamingKavita:
		if series == "" {
			return pathPart(title) + "/" + pathPart(title) + extension, true
		}
		switch {
		case sideStory:
			return series + "/" + pathPart(series+" - Side Story - "+title) + extension, true
		case proposal.SeriesIndex != nil && sensibleVolume(*proposal.SeriesIndex):
			return series + "/" + pathPart(series+" - Vol "+paddedVolume(*proposal.SeriesIndex)) + extension, true
		}
		return series + "/" + pathPart(series+" - "+title) + extension, true
	}
	return suggestedTarget(source, proposal), true
}
