package ingest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	MaximumDiscoveryItems  = 100
	maximumDiscoveryVisits = 25000
)

type DiscoveryItem struct {
	SourcePath      string   `json:"source_path"`
	Size            int64    `json:"size"`
	Kind            Kind     `json:"kind"`
	Proposal        Proposal `json:"proposal"`
	SuggestedTarget string   `json:"suggested_target"`
}

type DiscoveryPage struct {
	Items      []DiscoveryItem `json:"items"`
	NextCursor string          `json:"next_cursor,omitempty"`
	Truncated  bool            `json:"truncated,omitempty"`
}

// Discover returns a bounded, stable, read-only inventory of recognized media
// below the incoming root. Directory symlinks are never followed. Suggestions
// are previews only and still pass through Plan's confinement checks if used.
func (e *Executor) Discover(ctx context.Context, requested Kind, after string, limit int) (DiscoveryPage, error) {
	return e.DiscoverNamed(ctx, requested, after, limit, NamingDefault)
}

// DiscoverNamed is Discover with the managed-library layout the suggested targets follow.
func (e *Executor) DiscoverNamed(ctx context.Context, requested Kind, after string, limit int, naming string) (DiscoveryPage, error) {
	if !ValidNamingPreset(naming) {
		return DiscoveryPage{}, errors.New("unsupported naming preset")
	}
	if requested != "" && requested != Publication && requested != Music && requested != Video {
		return DiscoveryPage{}, errors.New("unsupported discovery kind")
	}
	if after != "" && !safeJournalPath(after) {
		return DiscoveryPage{}, errors.New("invalid discovery cursor")
	}
	if limit < 1 || limit > MaximumDiscoveryItems {
		limit = MaximumDiscoveryItems
	}
	items := make([]DiscoveryItem, 0, limit+1)
	visits := 0
	err := filepath.WalkDir(e.sourceRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		visits++
		if visits > maximumDiscoveryVisits {
			return fs.SkipAll
		}
		if path == e.sourceRoot || entry.IsDir() {
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		relative, err := filepath.Rel(e.sourceRoot, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if relative <= after {
			return nil
		}
		kind, recognized := kindForExtension(filepath.Ext(relative))
		if !recognized || (requested != "" && requested != kind) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > e.maxFileBytes {
			return nil
		}
		proposal := InferPath(kind, relative)
		if kind == Publication && strings.EqualFold(filepath.Ext(relative), ".epub") {
			// the book's own metadata beats a guess from its name; an unreadable book keeps the guess
			if embedded, err := ReadEmbedded(path); err == nil {
				proposal = Combine(proposal, embedded)
			}
		}
		target, _ := TargetFor(naming, relative, proposal) // a book that cannot be named is listed without a target, for review
		items = append(items, DiscoveryItem{SourcePath: relative, Size: info.Size(), Kind: kind, Proposal: proposal, SuggestedTarget: target})
		if len(items) > limit {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return DiscoveryPage{}, err
	}
	page := DiscoveryPage{Items: items}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		page.NextCursor = page.Items[len(page.Items)-1].SourcePath
	}
	if visits > maximumDiscoveryVisits {
		page.Truncated = true
	}
	return page, nil
}

func kindForExtension(extension string) (Kind, bool) {
	switch strings.ToLower(extension) {
	case ".epub", ".pdf", ".cbz", ".cbr", ".mobi", ".azw3":
		return Publication, true
	case ".mp3", ".m4a", ".m4b", ".flac", ".ogg", ".opus", ".wav", ".aac":
		return Music, true
	case ".mp4", ".mkv", ".webm", ".avi", ".mov", ".m4v":
		return Video, true
	default:
		return "", false
	}
}

func suggestedTarget(source string, proposal Proposal) string {
	extension := strings.ToLower(filepath.Ext(source))
	component := func(value string) string {
		value = strings.TrimSpace(value)
		value = strings.Map(func(character rune) rune {
			if character == '/' || character == '\\' || character < 32 {
				return '-'
			}
			return character
		}, value)
		return strings.Trim(value, " .")
	}
	var parts []string
	switch proposal.Kind {
	case Publication:
		if len(proposal.Authors) > 0 {
			parts = append(parts, component(proposal.Authors[0]))
		}
		if proposal.Series != "" {
			parts = append(parts, component(proposal.Series))
		}
		name := component(proposal.Title)
		if proposal.SeriesIndex != nil {
			volume := "Vol " + strconv.FormatFloat(*proposal.SeriesIndex, 'f', -1, 64)
			if proposal.Series != "" {
				volume = component(proposal.Series) + " - " + volume
			}
			name = volume + " - " + name
		}
		parts = append(parts, name+extension)
	case Music:
		parts = append(parts, component(proposal.AlbumArtist), component(proposal.Album))
		prefix := ""
		if proposal.Track > 0 {
			prefix = fmt.Sprintf("%02d - ", proposal.Track)
		}
		parts = append(parts, prefix+component(proposal.Title)+extension)
	case Video:
		if proposal.Series != "" && proposal.Episode > 0 {
			parts = append(parts, component(proposal.Series), fmt.Sprintf("Season %02d", proposal.Season), fmt.Sprintf("%s - S%02dE%02d - %s%s", component(proposal.Series), proposal.Season, proposal.Episode, component(proposal.Title), extension))
		} else {
			name := component(proposal.Title)
			if proposal.Year > 0 {
				name += fmt.Sprintf(" (%d)", proposal.Year)
			}
			parts = append(parts, name+extension)
		}
	}
	clean := parts[:0]
	for _, part := range parts {
		if part != "" && part != extension {
			clean = append(clean, part)
		}
	}
	if len(clean) == 0 {
		return filepath.ToSlash(filepath.Clean(source))
	}
	return strings.Join(clean, "/")
}
