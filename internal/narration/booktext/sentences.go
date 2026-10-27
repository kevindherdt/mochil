package booktext

import (
	"regexp"
	"strings"
	"unicode"
)

// space is what JavaScript's \s matches; the regexp package's \s is ASCII only, which would split
// sentences differently from the web reader around no-break spaces.
const space = `[\s\x{0b}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`

var (
	abbreviation = regexp.MustCompile(`(?i)\b(?:Mr|Mrs|Ms|Dr|Prof|St|Sr|Jr|vs|etc|e\.g|i\.e|dhr|mevr)$`)
	initials     = regexp.MustCompile(`(?:\b[A-Za-z]\.)+[A-Za-z]$`)
	sentenceEnd  = regexp.MustCompile(`[.!?…]["'”’»)\]]*(?:` + space + `+|$)`)
	hasWord      = regexp.MustCompile(`\w`)
	runsOfSpace  = regexp.MustCompile(space + `+`)
)

const (
	minWords = 3
	maxChars = 400
)

// span is a [from, to) range of runes in a block's text.
type span struct{ from, to int }

// spans cuts a block's text into one range per sentence, as sentenceSpans does in the web reader.
func spans(runes []rune) []span {
	text := string(runes)
	// Regular expressions report byte offsets; sentences are cut by rune.
	byteToRune := make(map[int]int, len(runes)+1)
	at := 0
	for i, r := range runes {
		byteToRune[at] = i
		at += len(string(r))
	}
	byteToRune[at] = len(runes)

	var cut []span
	start := 0
	for _, m := range sentenceEnd.FindAllStringIndex(text, -1) {
		if text[m[0]] == '.' {
			before := text[:m[0]]
			if abbreviation.MatchString(before) || initials.MatchString(before) {
				continue
			}
		}
		end := byteToRune[m[1]]
		// “Where?” she asked: a lowercase word after the closing quote continues the sentence.
		if end < len(runes) && unicode.IsLower(runes[end]) {
			continue
		}
		cut = append(cut, span{start, end})
		start = end
	}
	if strings.TrimSpace(string(runes[start:])) != "" {
		cut = append(cut, span{start, len(runes)})
	}
	// A greeting or an exclamation alone sounds clipped; read it with what follows.
	var merged []span
	for _, s := range cut {
		if n := len(merged); n > 0 && len(strings.Fields(string(runes[merged[n-1].from:merged[n-1].to]))) < minWords {
			merged[n-1].to = s.to
		} else {
			merged = append(merged, s)
		}
	}
	// A very long sentence is read in parts, at commas, so audio starts sooner and stays within limits.
	var parts []span
	for _, s := range merged {
		cursor := s.from
		for s.to-cursor > maxChars {
			window := string(runes[cursor : cursor+maxChars])
			cutAt := max(lastIndexRunes(window, ", "), lastIndexRunes(window, "; "), lastIndexRunes(window, ": "))
			var end int
			if cutAt > maxChars/3 {
				end = cursor + cutAt + 2
			} else if space := lastIndexRunes(window, " "); space > 0 {
				end = cursor + space + 1
			} else {
				end = cursor + maxChars
			}
			parts = append(parts, span{cursor, end})
			cursor = end
		}
		parts = append(parts, span{cursor, s.to})
	}
	var out []span
	for _, p := range parts {
		if hasWord.MatchString(string(runes[p.from:p.to])) {
			out = append(out, p)
		}
	}
	return out
}

// lastIndexRunes is strings.LastIndex, counted in runes (-1 when absent).
func lastIndexRunes(text, find string) int {
	i := strings.LastIndex(text, find)
	if i < 0 {
		return -1
	}
	return len([]rune(text[:i]))
}

// Lead limits for cutting a long sentence after its opening clause.
const (
	leadMin = 25
	leadMax = 90
	restMin = 30
)

var leadMark = regexp.MustCompile(`[,;:]` + space)

// leadEnd is where a long sentence's opening clause ends (in runes), or 0 for a sentence that is not cut.
func leadEnd(raw []rune) int {
	if len(raw) <= leadMin {
		return 0
	}
	// Search from leadMin on, as the web reader does.
	tail := string(raw[leadMin:])
	m := leadMark.FindStringIndex(tail)
	if m == nil {
		return 0
	}
	index := leadMin + len([]rune(tail[:m[0]]))
	if index < leadMax && len(raw)-index > restMin {
		return index + 1
	}
	return 0
}
