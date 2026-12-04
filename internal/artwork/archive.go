// Package artwork interprets publication artwork without depending on HTTP
// routes, storage adapters, or cache implementations.
package artwork

import (
	"archive/zip"
	"bytes"
	"io"
	"mime"
	"path"
	"strings"
)

const maximumArchiveCoverBytes = 20 << 20

// FromArchive returns the most likely cover image from an EPUB/CBZ-style ZIP.
// Explicitly named covers win; otherwise the first supported image is used.
func FromArchive(data []byte) ([]byte, string, bool) {
	return FromArchiveReader(bytes.NewReader(data), int64(len(data)))
}

// FromArchiveReader is FromArchive for a seekable source. Only the ZIP index
// and the cover entry are read, so a large publication is never loaded whole.
func FromArchiveReader(source io.ReaderAt, size int64) ([]byte, string, bool) {
	reader, err := zip.NewReader(source, size)
	if err != nil {
		return nil, "", false
	}
	var best *zip.File
	bestRank := -1
	for _, file := range reader.File {
		extension := strings.ToLower(path.Ext(file.Name))
		if extension != ".jpg" && extension != ".jpeg" && extension != ".png" && extension != ".webp" {
			continue
		}
		// First match of the best rank wins. Prepending every "cover" entry made the LAST one win, so
		// "back-cover.jpg" listed after "cover.jpg" became the book's cover; and a plain image was only
		// ever chosen by archive order.
		if rank := coverRank(file.Name); rank > bestRank {
			best, bestRank = file, rank
		}
	}
	if best == nil {
		return nil, "", false
	}
	candidates := []*zip.File{best}
	input, err := candidates[0].Open()
	if err != nil {
		return nil, "", false
	}
	defer input.Close()
	if candidates[0].UncompressedSize64 > maximumArchiveCoverBytes {
		return nil, "", false
	}
	image := make([]byte, 0, candidates[0].UncompressedSize64+1)
	buffer := bytes.NewBuffer(image)
	if _, err := io.Copy(buffer, io.LimitReader(input, maximumArchiveCoverBytes+1)); err != nil || buffer.Len() > maximumArchiveCoverBytes {
		return nil, "", false
	}
	image = buffer.Bytes()
	return image, mime.TypeByExtension(path.Ext(candidates[0].Name)), true
}

// coverRank scores an archive entry as a cover: a file named cover.* beats one that merely mentions it,
// which beats any other image; back and spine covers are never preferred over a plain image.
func coverRank(name string) int {
	base := strings.ToLower(strings.TrimSuffix(path.Base(name), path.Ext(name)))
	switch {
	case base == "cover" || base == "cover-image" || base == "cover_image" || base == "front" || base == "frontcover" || base == "front-cover":
		return 3
	case strings.Contains(base, "back") || strings.Contains(base, "spine"):
		return 0
	case strings.Contains(base, "cover"):
		return 2
	}
	return 1
}
