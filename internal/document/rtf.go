package document

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type rtfState struct {
	ignored bool
	uc      int
	skip    int
}

var ignoredRTFDestinations = map[string]bool{
	"annotation": true, "colortbl": true, "datafield": true, "filetbl": true,
	"fonttbl": true, "footer": true, "footerf": true, "footerl": true,
	"footerr": true, "footnote": true, "generator": true, "header": true,
	"headerf": true, "headerl": true, "headerr": true, "info": true,
	"listoverridetable": true, "listtable": true, "object": true, "pict": true,
	"stylesheet": true,
}

func decodeRTF(input []byte, maxBytes int64) ([]byte, error) {
	if len(input) < 6 || !strings.HasPrefix(string(input[:min(len(input), 6)]), "{\\rtf") {
		return nil, ErrTextMalformed
	}
	states := []rtfState{{uc: 1}}
	var output strings.Builder
	appendRune := func(value rune) error {
		if int64(output.Len()+utf8.RuneLen(value)) > maxBytes {
			return ErrTextTooLarge
		}
		output.WriteRune(value)
		return nil
	}
	for index := 0; index < len(input); {
		state := &states[len(states)-1]
		switch input[index] {
		case '{':
			if len(states) >= 256 {
				return nil, ErrTextMalformed
			}
			states = append(states, *state)
			index++
		case '}':
			if len(states) == 1 {
				return nil, ErrTextMalformed
			}
			states = states[:len(states)-1]
			index++
		case '\\':
			index++
			if index >= len(input) {
				return nil, ErrTextMalformed
			}
			state = &states[len(states)-1]
			symbol := input[index]
			if symbol == '\\' || symbol == '{' || symbol == '}' {
				index++
				if state.skip > 0 {
					state.skip--
					continue
				}
				if !state.ignored {
					if err := appendRune(rune(symbol)); err != nil {
						return nil, err
					}
				}
				continue
			}
			if symbol == '\'' {
				if index+2 >= len(input) {
					return nil, ErrTextMalformed
				}
				value, err := strconv.ParseUint(string(input[index+1:index+3]), 16, 8)
				if err != nil {
					return nil, ErrTextMalformed
				}
				index += 3
				if state.skip > 0 {
					state.skip--
					continue
				}
				if !state.ignored {
					if err := appendRune(windows1252(byte(value))); err != nil {
						return nil, err
					}
				}
				continue
			}
			if !unicode.IsLetter(rune(symbol)) {
				index++
				if symbol == '*' {
					state.ignored = true
					continue
				}
				if state.skip > 0 {
					state.skip--
					continue
				}
				if !state.ignored && (symbol == '~' || symbol == '_') {
					value := ' '
					if symbol == '_' {
						value = '-'
					}
					if err := appendRune(value); err != nil {
						return nil, err
					}
				}
				continue
			}
			start := index
			for index < len(input) && unicode.IsLetter(rune(input[index])) {
				index++
			}
			word := string(input[start:index])
			numberStart := index
			if index < len(input) && (input[index] == '-' || input[index] == '+') {
				index++
			}
			for index < len(input) && input[index] >= '0' && input[index] <= '9' {
				index++
			}
			numberText := string(input[numberStart:index])
			if index < len(input) && input[index] == ' ' {
				index++
			}
			if ignoredRTFDestinations[word] {
				state.ignored = true
			}
			if state.ignored {
				continue
			}
			switch word {
			case "par", "line":
				if err := appendRune('\n'); err != nil {
					return nil, err
				}
			case "tab":
				if err := appendRune('\t'); err != nil {
					return nil, err
				}
			case "uc":
				if value, err := strconv.Atoi(numberText); err == nil && value >= 0 && value <= 16 {
					state.uc = value
				}
			case "emdash":
				if err := appendRune('—'); err != nil {
					return nil, err
				}
			case "endash":
				if err := appendRune('–'); err != nil {
					return nil, err
				}
			case "bullet":
				if err := appendRune('•'); err != nil {
					return nil, err
				}
			case "lquote":
				if err := appendRune('‘'); err != nil {
					return nil, err
				}
			case "rquote":
				if err := appendRune('’'); err != nil {
					return nil, err
				}
			case "ldblquote":
				if err := appendRune('“'); err != nil {
					return nil, err
				}
			case "rdblquote":
				if err := appendRune('”'); err != nil {
					return nil, err
				}
			case "emspace", "enspace", "qmspace":
				if err := appendRune(' '); err != nil {
					return nil, err
				}
			case "u":
				value, err := strconv.Atoi(numberText)
				if err != nil {
					return nil, ErrTextMalformed
				}
				if value < 0 {
					value += 65536
				}
				if err := appendRune(rune(value)); err != nil {
					return nil, err
				}
				state.skip = state.uc
			}
		default:
			value := input[index]
			index++
			if value == '\r' || value == '\n' {
				continue
			}
			if state.skip > 0 {
				state.skip--
				continue
			}
			if !state.ignored {
				if err := appendRune(windows1252(value)); err != nil {
					return nil, err
				}
			}
		}
	}
	if len(states) != 1 {
		return nil, ErrTextMalformed
	}
	return []byte(strings.TrimSpace(output.String())), nil
}

func windows1252(value byte) rune {
	if value < 0x80 || value >= 0xa0 {
		return rune(value)
	}
	const replacements = "€�‚ƒ„…†‡ˆ‰Š‹Œ�Ž��‘’“”•–—˜™š›œ�žŸ"
	return []rune(replacements)[value-0x80]
}
