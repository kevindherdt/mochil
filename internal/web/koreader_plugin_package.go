package web

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"fmt"
	"time"
)

// koReaderPluginVersion changes whenever main.lua does, so devices can tell
// which build they run.
const koReaderPluginVersion = "1.1.0"

//go:embed koreader_plugin/main.lua
var koReaderPluginLua string

func buildKoReaderPlugin(serverURL, token string) ([]byte, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	files := []struct{ name, body string }{
		{"bobobooks.koplugin/_meta.lua", fmt.Sprintf(`local _ = require("gettext")
return { fullname = _("BoboBooks Sync"), description = _("Accurate reading-position and highlight sync between KOReader and BoboBooks."), version = %q }
`, koReaderPluginVersion)},
		{"bobobooks.koplugin/bobobooks_config.lua", fmt.Sprintf("return { server_url = %q, token = %q }\n", serverURL, token)},
		{"bobobooks.koplugin/main.lua", koReaderPluginLua},
		{"bobobooks.koplugin/README.txt", "BoboBooks Sync\n\nExtract the bobobooks.koplugin folder into koreader/plugins/ and restart KOReader. The plugin is already paired with your server and synchronizes reading positions and highlights. You can generate and install separate packages on your Kobo, Boox, phone, and tablet; existing devices remain paired.\n"},
	}
	for _, file := range files {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: file.name, Method: zip.Deflate, Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			return nil, err
		}
		if _, err = f.Write([]byte(file.body)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
