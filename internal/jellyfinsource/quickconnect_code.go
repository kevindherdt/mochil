package jellyfinsource

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"unicode"
)

func newPendingID() (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func formatQuickConnectCode(raw string) string {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToUpper(r)
		}
		return -1
	}, raw)
	runes := []rune(cleaned)
	var out strings.Builder
	for index := 0; index < len(runes); index += 3 {
		if index > 0 {
			out.WriteByte(' ')
		}
		end := index + 3
		if end > len(runes) {
			end = len(runes)
		}
		out.WriteString(string(runes[index:end]))
	}
	return out.String()
}
