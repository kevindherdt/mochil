package web

import (
	"errors"
	"math"
	"net/http"
	"strings"

	"mochil/internal/reading"
)

func (m *multiServer) koReaderPlugin(w http.ResponseWriter, r *http.Request) {
	if m.devices == nil || m.reading == nil || m.kosync == nil || m.cfg.PublicURL == "" {
		http.Error(w, "The Mochil plugin requires built-in sync and public_url", http.StatusNotImplemented)
		return
	}
	if r.URL.Path == "/api/koreader/plugin.zip" && r.Method == http.MethodPost {
		token, err := m.devices.issue(m.readingAccount(r))
		if err != nil {
			if errors.Is(err, errKoReaderDeviceLimit) {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			http.Error(w, "Could not create plugin token", 500)
			return
		}
		archive, err := buildKoReaderPlugin(strings.TrimRight(m.cfg.PublicURL, "/"), token)
		if err != nil {
			http.Error(w, "Could not package plugin", 500)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="mochil.koplugin.zip"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(archive)
		return
	}
	progressRequest := strings.HasPrefix(r.URL.Path, "/api/koreader/v1/progress/")
	annotationRequest := strings.HasPrefix(r.URL.Path, "/api/koreader/v1/annotations/")
	finishedRequest := strings.HasPrefix(r.URL.Path, "/api/koreader/v1/finished/")
	vaultHTMLRequest := strings.HasPrefix(r.URL.Path, "/api/koreader/v1/vault/") && strings.HasSuffix(r.URL.Path, ".html")
	// The book dialog shows a cover; a device speaks Bearer, so it needs its own route rather than /covers/.
	coverRequest := strings.HasPrefix(r.URL.Path, "/api/koreader/v1/cover/")
	// Parking a book (on hold / dropped / read) is a device action too, not only a browser one.
	statusSetRequest := strings.HasPrefix(r.URL.Path, "/api/koreader/v1/status/")
	// The dialog offers the next volume of a series; the device asks the catalogue rather than guessing.
	seriesRequest := strings.HasPrefix(r.URL.Path, "/api/koreader/v1/series/")
	updateRequest := r.URL.Path == "/api/koreader/v1/plugin/manifest" || r.URL.Path == "/api/koreader/v1/plugin/core.lua"
	deviceRequest := r.URL.Path == "/api/koreader/v1/device"
	if !progressRequest && !annotationRequest && !updateRequest && !deviceRequest && !finishedRequest && !vaultHTMLRequest && !coverRequest && !statusSetRequest {
		browsing := r.URL.Path == "/api/koreader/v1/browse" || r.URL.Path == "/api/koreader/v1/continue" || r.URL.Path == "/api/koreader/v1/stats" || strings.HasPrefix(r.URL.Path, "/api/koreader/v1/download/") || strings.HasPrefix(r.URL.Path, "/api/koreader/v1/pages/") || strings.HasPrefix(r.URL.Path, "/api/koreader/v1/series/")
		if (r.URL.Path != "/api/koreader/v1/status" && r.URL.Path != "/api/koreader/v1/home" && r.URL.Path != "/api/koreader/v1/wiki.html" && !browsing) || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
	}
	token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	account, ok := m.devices.authenticate(token)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_device_token"})
		return
	}
	// A token outlives a disabled account otherwise: unlike the Android routes this
	// one never asked the account store, so disabling a reader did not lock its
	// KOReader out of browsing, downloading or writing progress.
	if m.accountStore() != nil {
		if _, exists := m.accountStore().IdentityByID(account); !exists {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "The device account is disabled or unavailable"})
			return
		}
	}
	if deviceRequest {
		if r.Method != http.MethodDelete {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := m.devices.revokeToken(account, token); err != nil {
			http.Error(w, "Could not disconnect this device", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if updateRequest {
		// Only a paired device may fetch the plugin, and only to replace itself.
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if strings.HasSuffix(r.URL.Path, "/manifest") {
			writeJSON(w, http.StatusOK, koReaderPluginManifest())
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(koReaderCoreLua))
		return
	}
	if r.URL.Path == "/api/koreader/v1/browse" {
		m.serveKoReaderBrowse(w, r, account)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/koreader/v1/download/") {
		m.serveKoReaderDownload(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/koreader/v1/pages/") {
		m.serveKoReaderPage(w, r)
		return
	}
	if r.URL.Path == "/api/koreader/v1/home" {
		m.serveKoReaderHome(w, account)
		return
	}
	if r.URL.Path == "/api/koreader/v1/continue" {
		m.serveKoReaderContinue(w, r, account)
		return
	}
	if r.URL.Path == "/api/koreader/v1/stats" {
		m.serveKoReaderStats(w, r, account)
		return
	}
	if r.URL.Path == "/api/koreader/v1/status" {
		writeJSON(w, http.StatusOK, map[string]any{"connected": true, "account": account, "server": strings.TrimRight(m.cfg.PublicURL, "/")})
		return
	}
	if r.URL.Path == "/api/koreader/v1/wiki.html" {
		if m.wiki == nil {
			http.Error(w, "Notes are unavailable", http.StatusNotImplemented)
			return
		}
		m.koReaderWikiHTML(w, r, account)
		return
	}
	if vaultHTMLRequest {
		libraryID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/koreader/v1/vault/"), ".html")
		m.koReaderVaultHTML(w, r, libraryID)
		return
	}
	if statusSetRequest {
		m.serveKoReaderStatus(w, r, account)
		return
	}
	if seriesRequest {
		m.serveKoReaderSeries(w, r, account)
		return
	}
	if coverRequest {
		// Same handler the browser uses (variants, provider artwork, disk cache); only the
		// authentication in front of it differs.
		inner := r.Clone(r.Context())
		inner.URL.Path = "/covers/" + strings.TrimPrefix(r.URL.Path, "/api/koreader/v1/cover/")
		m.cover(w, inner)
		return
	}
	if finishedRequest {
		m.serveKoReaderFinished(w, r, account)
		return
	}
	if annotationRequest && m.annotations == nil {
		http.Error(w, "Annotation sync is unavailable", http.StatusNotImplemented)
		return
	}
	if annotationRequest && r.URL.Path == "/api/koreader/v1/annotations/export" {
		m.exportAnnotations(w, r, account)
		return
	}
	if annotationRequest && strings.HasSuffix(r.URL.Path, "/notes") {
		digest := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/koreader/v1/annotations/"), "/notes"))
		if !koSyncDocumentID.MatchString(digest) {
			http.Error(w, "Invalid document", 400)
			return
		}
		position, exists := m.readingSync.FindDocument(account, digest)
		if !exists {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "book_not_linked"})
			return
		}
		m.annotationsToNotes(w, r, account, position.LibraryID, position.BookID)
		return
	}
	prefix := "/api/koreader/v1/progress/"
	if annotationRequest {
		prefix = "/api/koreader/v1/annotations/"
	}
	document := strings.ToLower(strings.TrimPrefix(r.URL.Path, prefix))
	if !koSyncDocumentID.MatchString(document) {
		http.Error(w, "Invalid document", 400)
		return
	}
	position, exists := m.readingSync.FindDocument(account, document)
	if annotationRequest {
		if !exists {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "book_not_linked"})
			return
		}
		m.serveAnnotations(w, r, account, position.LibraryID, position.BookID)
		return
	}
	if !exists && m.publications != nil {
		for _, candidate := range m.reading.List(account, false) {
			lib, book, found := m.findBook(candidate.LibraryID + "/" + candidate.BookID)
			if !found {
				continue
			}
			if digest, ready := publicationDigest(m.publications, lib.ID, book); ready && digest == document {
				var err error
				position, err = m.readingSync.Link(account, lib.ID, book.ID, document)
				if err != nil {
					http.Error(w, "Could not link book", http.StatusInternalServerError)
					return
				}
				exists = true
				break
			}
		}
	}
	if r.Method == http.MethodGet {
		if m.cfg.DisableKoSyncWebReaderBridge {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "web_reader_bridge_disabled"})
			return
		}
		if !exists {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "book_not_linked"})
			return
		}
		position = reading.DevicePosition(position)
		writeJSON(w, http.StatusOK, map[string]any{"position": position})
		return
	}
	if r.Method != http.MethodPut {
		http.Error(w, "Method not allowed", 405)
		return
	}
	var request struct {
		Progress    string     `json:"progress"`
		Percentage  float64    `json:"percentage"`
		Device      string     `json:"device"`
		DeviceID    string     `json:"device_id"`
		Timestamp   int64      `json:"timestamp"`
		Filename    string     `json:"filename"`
		Title       string     `json:"title"`
		Authors     string     `json:"authors"`
		Identifiers string     `json:"identifiers"`
		Series      string     `json:"series"`
		SeriesIndex *float64   `json:"series_index"`
		TextAnchor  *webAnchor `json:"text_anchor"`
		Finished    bool       `json:"finished"`
	}
	if decodeJSONRequest(w, r, 32<<10, &request, false) != nil || request.Progress == "" || request.Percentage < 0 || request.Percentage > 1 || request.Timestamp <= 0 || len(request.Filename) > 1024 || len(request.Title) > 1024 || len(request.Authors) > 2048 || len(request.Identifiers) > 2048 || len(request.Series) > 1024 || (request.SeriesIndex != nil && (math.IsNaN(*request.SeriesIndex) || math.IsInf(*request.SeriesIndex, 0))) || !validWebAnchor(request.TextAnchor) {
		http.Error(w, "Invalid progress", 400)
		return
	}
	passiveLink := false // a first link of a book that already has a position: the push must not move it
	if exists && !request.Finished && request.Percentage <= 0.002 && position.Fraction > 0.002 {
		// An already-linked book opened at page one and closed before the device's first pull pushes near 0%.
		// Like a first link, that is a passive open, not a reading: keep the stored place.
		passiveLink = true
	}
	if !exists {
		evidence := publicationIdentityEvidence{Title: request.Title, Authors: request.Authors, Identifiers: request.Identifiers, Series: request.Series, SeriesIndex: request.SeriesIndex}
		matches := make([]koReaderBookMatch, 0, 1)
		for _, lib := range m.libraries {
			if lib.Store == nil {
				continue
			}
			for _, book := range lib.Store.Books() {
				if (request.Filename != "" && koReaderFilenameMatchesBook(request.Filename, book)) || publicationIdentityMatchesBook(evidence, book) {
					matches = append(matches, koReaderBookMatch{libraryID: lib.ID, bookID: book.ID})
				}
			}
		}
		matches = preferActiveKoReaderMatch(matches, m.reading.List(account, false))
		if len(matches) == 1 {
			var linkErr error
			position, linkErr = m.readingSync.Link(account, matches[0].libraryID, matches[0].bookID, document)
			if linkErr != nil {
				http.Error(w, "Could not link book", http.StatusInternalServerError)
				return
			}
			// This document has never synced before, so the position in this push is a passive open, not a
			// reading: a second copy of the same book (epub vs kepub, a re-download, a converted file) opens at
			// its own page one. Accepting it would rewind a book that is already part-way through for every
			// device, so a book that already has a position keeps it and this device is offered it on its next
			// pull -- exactly what a newer position from anywhere else means.
			passiveLink = position.Fraction > 0.002 || position.Finished || position.KoSyncSeenAt > 0
			// Unless this push is ahead of what the library already holds: a copy that was read offline to 90%
			// while the library sits at 62% is progress, and a passive open can never be further on than the
			// position it is being compared with. Only equal or backwards pushes are an open.
			if passiveLink && (request.Finished || request.Percentage > position.Fraction+0.002) {
				passiveLink = false
			}
			exists = true
		}
	}
	if m.kosync != nil && !passiveLink {
		// The sync store is keyed by user name; an account's id is a random string. Without a sync user the mirror
		// for stock KOReader clients is skipped, the position itself is recorded below either way.
		if syncAccount := m.koSyncUserFor(account); syncAccount != "" {
			if _, err := m.kosync.setProgress(syncAccount, koSyncProgress{Document: document, Progress: request.Progress, Percentage: request.Percentage, Device: request.Device, DeviceID: request.DeviceID, Timestamp: request.Timestamp}); err != nil {
				http.Error(w, "KoSync account is unavailable", http.StatusConflict)
				return
			}
		}
	}
	if exists && !passiveLink && request.TextAnchor == nil {
		request.TextAnchor = m.anchorForKoReader(position.LibraryID, position.BookID, request.Progress)
	}
	if exists && !passiveLink {
		var err error
		position, err = m.readingSync.Record(account, position.LibraryID, position.BookID, reading.SyncProgress{
			Document: document, Progress: request.Progress, Percentage: request.Percentage,
			Device: request.Device, DeviceID: request.DeviceID, Timestamp: request.Timestamp,
		}, request.TextAnchor)
		if err != nil {
			http.Error(w, "Could not save progress", http.StatusInternalServerError)
			return
		}
	}
	// "Finished" was chosen on the device; the position stays where the reader left it. Without the flag the usual
	// rule applies (98% or more is read), so a book that is no longer marked complete is being read again.
	if exists && !passiveLink && request.Finished && !position.Finished {
		var err error
		position, err = m.reading.SetFinished(account, position.LibraryID, position.BookID, true)
		if err != nil {
			http.Error(w, "Could not save progress", http.StatusInternalServerError)
			return
		}
	}
	saved := exists && !passiveLink
	answer := map[string]any{"saved": saved, "linked": exists}
	// A successful push must return the stored position's server timestamp so the
	// device can keep it as its seen watermark instead of re-offering older ones.
	if saved {
		answer["updated_at"] = position.UpdatedAt
	}
	writeJSON(w, http.StatusOK, answer)
}

// koSyncUserFor names the sync-store user that mirrors an account's KOReader progress, or "" when it has none.
func (m *multiServer) koSyncUserFor(account string) string {
	// A configured KoSync username is one person's account on whatever server it
	// points at, not a shared key: handing it to every signed-in reader let one
	// account read another's progress and write over it. Only the configured
	// owner may use it; everyone else resolves to their own KoSync user.
	if m.cfg.KoSyncUsername != "" && (m.accountStore() == nil || account == m.cfg.Username) {
		return m.cfg.KoSyncUsername
	}
	name := account
	if m.accountStore() != nil {
		identity, ok := m.accountStore().IdentityByID(account)
		if !ok {
			return ""
		}
		name = identity.Username
	}
	m.kosync.mu.RLock()
	defer m.kosync.mu.RUnlock()
	if m.kosync.data.Users[name] == nil {
		return ""
	}
	return name
}
