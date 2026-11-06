package catalog

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"sort"
	"strings"
	"unicode"
)

const maximumPageBytes = 128 << 20

type zipPageReader struct {
	page io.ReadCloser
	zip  *zip.ReadCloser
}

func (r *zipPageReader) Read(buffer []byte) (int, error) { return r.page.Read(buffer) }
func (r *zipPageReader) Close() error {
	pageErr := r.page.Close()
	zipErr := r.zip.Close()
	if pageErr != nil {
		return pageErr
	}
	return zipErr
}

func (s *Store) Page(_ context.Context, book Book, index int) (Page, error) {
	if book.Format != "cbz" || index < 0 {
		return Page{}, errors.New("page streaming is not available")
	}
	path, err := s.safeAbsolutePath(book)
	if err != nil {
		return Page{}, err
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return Page{}, err
	}
	pages := make([]*zip.File, 0, book.PageCount)
	for _, entry := range zr.File {
		if isPageImage(entry.Name) && !entry.FileInfo().IsDir() {
			pages = append(pages, entry)
		}
	}
	sort.SliceStable(pages, func(i, j int) bool { return naturalLess(pages[i].Name, pages[j].Name) })
	if index >= len(pages) {
		_ = zr.Close()
		return Page{}, errors.New("page index is out of range")
	}
	entry := pages[index]
	if entry.UncompressedSize64 > maximumPageBytes {
		_ = zr.Close()
		return Page{}, errors.New("page exceeds the decompressed size limit")
	}
	reader, err := entry.Open()
	if err != nil {
		_ = zr.Close()
		return Page{}, err
	}
	return Page{
		Reader:    &zipPageReader{page: reader, zip: zr},
		MediaType: pageMediaType(entry.Name),
		Size:      int64(entry.UncompressedSize64),
	}, nil
}

func naturalLess(left, right string) bool {
	a := []rune(strings.ToLower(left))
	b := []rune(strings.ToLower(right))
	for ai, bi := 0, 0; ai < len(a) && bi < len(b); {
		if unicode.IsDigit(a[ai]) && unicode.IsDigit(b[bi]) {
			aStart, bStart := ai, bi
			for ai < len(a) && unicode.IsDigit(a[ai]) {
				ai++
			}
			for bi < len(b) && unicode.IsDigit(b[bi]) {
				bi++
			}
			aNumber := strings.TrimLeft(string(a[aStart:ai]), "0")
			bNumber := strings.TrimLeft(string(b[bStart:bi]), "0")
			if aNumber == "" {
				aNumber = "0"
			}
			if bNumber == "" {
				bNumber = "0"
			}
			if len(aNumber) != len(bNumber) {
				return len(aNumber) < len(bNumber)
			}
			if aNumber != bNumber {
				return aNumber < bNumber
			}
			continue
		}
		if a[ai] != b[bi] {
			return a[ai] < b[bi]
		}
		ai++
		bi++
	}
	return len(a) < len(b)
}
