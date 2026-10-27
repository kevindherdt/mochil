package web

import (
	"crypto/md5"
	"encoding/hex"
	"io"

	"opdshelf/internal/acquisition"
	"opdshelf/internal/catalog"
)

func koSyncPartialMD5(reader io.ReaderAt) string {
	hash := md5.New()
	buffer := make([]byte, 1024)
	for offset, sample := int64(256), 0; sample < 12; offset, sample = offset*4, sample+1 {
		n, err := reader.ReadAt(buffer, offset)
		if n > 0 {
			_, _ = hash.Write(buffer[:n])
		}
		if err != nil {
			break
		}
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func koSyncFilenameMD5(filename string) string {
	sum := md5.Sum([]byte(filename))
	return hex.EncodeToString(sum[:])
}

func publicationDigest(cache *acquisition.PublicationCache, libraryID string, book catalog.Book) (string, bool) {
	file, _, ok := cache.Open(libraryID, book)
	if !ok {
		return "", false
	}
	defer file.Close()
	return koSyncPartialMD5(file), true
}
