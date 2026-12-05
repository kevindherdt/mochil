package appconfig

import (
	"bytes"
	"os"
	"testing"
)

func TestExampleConfigDecodes(t *testing.T) {
	b, err := os.ReadFile("../../mochil.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(bytes.NewReader(b), ""); err != nil {
		t.Fatalf("mochil.example.json does not decode: %v", err)
	}
}
