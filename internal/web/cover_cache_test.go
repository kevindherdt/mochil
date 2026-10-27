package web

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"testing"
	"time"
)

func testJPEG(t *testing.T, width, height int, seed uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x)%251 ^ seed, uint8(y)%241 ^ seed, uint8(x+y)%239 ^ seed, 255})
		}
	}
	var output bytes.Buffer
	if err := jpeg.Encode(&output, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func TestCoverCacheResizesAndEncodesJPEG(t *testing.T) {
	cache := &coverCache{maximumWidth: 600, maximumHeight: 900, jpegQuality: 82}
	optimized, ok := cache.optimize(testJPEG(t, 1200, 1800, 7))
	if !ok {
		t.Fatal("cover optimization failed")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(optimized))
	if err != nil {
		t.Fatal(err)
	}
	if format != "jpeg" || config.Width != 600 || config.Height != 900 {
		t.Fatalf("unexpected optimized cover: %s %dx%d", format, config.Width, config.Height)
	}
}

func TestCoverCacheEvictsLeastRecentlyUsed(t *testing.T) {
	cache := &coverCache{directory: t.TempDir(), maximumBytes: 1 << 30, maximumWidth: 300, maximumHeight: 450, jpegQuality: 75}
	if _, ok := cache.write("books", "old", testJPEG(t, 400, 600, 1)); !ok {
		t.Fatal("write old cover")
	}
	if _, ok := cache.write("books", "new", testJPEG(t, 400, 600, 2)); !ok {
		t.Fatal("write new cover")
	}
	oldPath, newPath := cache.path("books", "old"), cache.path("books", "new")
	oldInfo, _ := os.Stat(oldPath)
	newInfo, _ := os.Stat(newPath)
	oldTime := time.Now().Add(-time.Hour)
	_ = os.Chtimes(oldPath, oldTime, oldTime)
	cache.maximumBytes = oldInfo.Size() + newInfo.Size() - 1
	cache.mu.Lock()
	cache.evictLocked()
	cache.mu.Unlock()
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old cover was not evicted: %v", err)
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("new cover was evicted: %v", err)
	}
}

func TestCoverThumbnailIsSmallerAndCached(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 600, 900))
	for i := range source.Pix {
		source.Pix[i] = byte(i % 251)
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, source, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	cache := newCoverCache(t.TempDir(), 0, 600, 900, 82, nil)
	small, ok := cache.thumbnail("books", "id-w240", encoded.Bytes(), 240)
	if !ok {
		t.Fatal("thumbnail failed")
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(small))
	if err != nil || config.Width != 240 || config.Height != 360 {
		t.Fatalf("thumbnail is %dx%d (%v)", config.Width, config.Height, err)
	}
	if len(small) >= encoded.Len() {
		t.Fatalf("thumbnail %d bytes is not smaller than %d", len(small), encoded.Len())
	}
	if cached, ok := cache.read("books", "id-w240"); !ok || !bytes.Equal(cached, small) {
		t.Fatal("thumbnail must be served from the cache afterwards")
	}
	for value, want := range map[string]int{"160": 160, "240": 240, "360": 360, "": 0, "9999": 0, "abc": 0} {
		if got := coverVariantWidth(value); got != want {
			t.Fatalf("coverVariantWidth(%q) = %d, want %d", value, got, want)
		}
	}
}
