package catalog

import (
	"os"
	"path/filepath"

	"opdshelf/internal/statefile"
)

func loadCachePath(path string) cacheFile {
	if path == "" {
		return cacheFile{}
	}
	var cache cacheFile
	if statefile.DecodeJSON(path, statefile.MaximumCatalogueBytes, &cache) != nil || cache.Version != catalogCacheVersion || len(cache.Books) > maxManifestItems {
		return cacheFile{}
	}
	return cache
}

func saveCachePath(path string, cache cacheFile) error {
	if path == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".opdshelf-cache-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err = statefile.EncodeJSON(tmp, statefile.MaximumCatalogueBytes, cache, true); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(name, path); err != nil {
		_ = os.Remove(path)
		err = os.Rename(name, path)
	}
	return err
}
