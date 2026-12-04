package appconfig

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// The scan interval is the one setting with a floor, and it lives in its own file because both spellings of it need
// the same rule: the global scan_every and a library's own. The floor exists because a value under a minute rescans
// every library every second, which is a scanner loop rather than a setting.

// ScanDuration is how often every library is rescanned, as the global setting asks.
func (cfg Config) ScanDuration() (time.Duration, error) {
	d, err := time.ParseDuration(cfg.ScanEvery)
	if err != nil {
		return 0, fmt.Errorf("invalid scan_every %q: %w", cfg.ScanEvery, err)
	}
	if err := checkScanEvery(d); err != nil {
		return 0, err
	}
	return d, nil
}

// ScanDuration is how often this library is rescanned; fallback is the global interval.
func (library Library) ScanDuration(fallback time.Duration) (time.Duration, error) {
	if strings.TrimSpace(library.ScanEvery) == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(library.ScanEvery))
	if err != nil {
		return 0, fmt.Errorf("invalid scan_every %q: %w", library.ScanEvery, err)
	}
	if err := checkScanEvery(d); err != nil {
		return 0, err
	}
	return d, nil
}

// checkScanEvery rejects a negative interval and one that is positive but under a minute. Zero means "do not scan".
func checkScanEvery(d time.Duration) error {
	if d < 0 {
		return errors.New("scan_every cannot be negative")
	}
	if d > 0 && d < time.Minute {
		return errors.New("scan_every must be 0 or at least 1m")
	}
	return nil
}
