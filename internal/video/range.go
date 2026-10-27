package video

import (
	"strconv"
	"strings"
)

// ValidSingleRange accepts the single RFC 7233 byte-range forms browsers use
// for seeking. Multi-range responses are intentionally outside this bounded
// proxy capability.
func ValidSingleRange(value string, size int64) bool {
	if value == "" {
		return true
	}
	if size <= 0 || !strings.HasPrefix(value, "bytes=") || strings.Contains(value, ",") {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(value, "bytes="), "-")
	if len(parts) != 2 || parts[0] == "" && parts[1] == "" {
		return false
	}
	if parts[0] == "" {
		suffix, err := strconv.ParseInt(parts[1], 10, 64)
		return err == nil && suffix > 0
	}
	start, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || start < 0 || start >= size {
		return false
	}
	if parts[1] == "" {
		return true
	}
	end, err := strconv.ParseInt(parts[1], 10, 64)
	return err == nil && end >= start
}
