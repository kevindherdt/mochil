package settings

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReadRedactsAndUpdatePreservesPassword(t *testing.T) {
	stored := []byte(`{"kosync":{"username":"reader","password":"secret"},"libraries":[]}`)
	s := Service{ReadSource: func() ([]byte, error) { return stored, nil }, SaveSource: func(data []byte) error { stored = append([]byte(nil), data...); return nil }, EffectiveUser: "reader", PasswordConfigured: true}
	shown, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(shown), "secret") || !strings.Contains(string(shown), "password_configured") {
		t.Fatalf("unsafe response: %s", shown)
	}
	if _, err = s.Update([]byte(`{"kosync":{"username":"reader","password":""},"libraries":[]}`)); err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err = json.Unmarshal(stored, &saved); err != nil {
		t.Fatal(err)
	}
	sync := saved["kosync"].(map[string]any)
	if sync["password"] != "secret" {
		t.Fatalf("password was not preserved: %#v", sync)
	}
}

func TestRejectsNonObjectAndOversize(t *testing.T) {
	s := Service{ReadSource: func() ([]byte, error) { return []byte(`{}`), nil }, SaveSource: func([]byte) error { return nil }}
	if _, err := s.Update([]byte(`[]`)); err == nil {
		t.Fatal("accepted array")
	}
	if _, err := s.Update(make([]byte, MaximumBytes+1)); err == nil {
		t.Fatal("accepted oversized settings")
	}
}

func TestProviderTokensAreRedactedAndPreserved(t *testing.T) {
	stored := []byte(`{"metadata_providers":{"hardcover_token":"book-secret","tmdb_token":"video-secret"},"libraries":[]}`)
	s := Service{ReadSource: func() ([]byte, error) { return stored, nil }, SaveSource: func(data []byte) error { stored = append([]byte(nil), data...); return nil }}
	shown, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(shown), "secret") || !strings.Contains(string(shown), "hardcover_token_configured") || !strings.Contains(string(shown), "tmdb_token_configured") {
		t.Fatalf("unsafe provider response: %s", shown)
	}
	if _, err = s.Update([]byte(`{"metadata_providers":{"hardcover_token":"","tmdb_token":""},"libraries":[]}`)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(stored), "book-secret") || !strings.Contains(string(stored), "video-secret") {
		t.Fatalf("tokens were not preserved: %s", stored)
	}
}

func TestRetiredExternalSourcesAreNeitherExposedNorSaved(t *testing.T) {
	stored := []byte(`{"external_sources":{"retired":{"url":"https://source.example","username":"reader","password":"source-secret"}},"libraries":[]}`)
	s := Service{ReadSource: func() ([]byte, error) { return stored, nil }, SaveSource: func(data []byte) error { stored = append([]byte(nil), data...); return nil }}
	shown, err := s.Read()
	if err != nil || strings.Contains(string(shown), "external_sources") || strings.Contains(string(shown), "source-secret") {
		t.Fatalf("shown=%s err=%v", shown, err)
	}
	if _, err = s.Update([]byte(`{"external_sources":{"retired":{"url":"https://source.example","password":"new-secret"}},"libraries":[]}`)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stored), "external_sources") || strings.Contains(string(stored), "secret") {
		t.Fatalf("stored=%s", stored)
	}
}
