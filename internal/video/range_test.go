package video

import "testing"

func TestValidSingleRange(t *testing.T) {
	for value, valid := range map[string]bool{
		"": true, "bytes=0-4": true, "bytes=2-": true, "bytes=-3": true,
		"bytes=5-6": false, "bytes=4-2": false, "bytes=0-1,3-4": false,
		"items=0-1": false, "bytes=-": false,
	} {
		if got := ValidSingleRange(value, 5); got != valid {
			t.Errorf("ValidSingleRange(%q) = %v, want %v", value, got, valid)
		}
	}
}
