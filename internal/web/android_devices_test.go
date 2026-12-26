package web

import (
	"os"
	"testing"
)

func TestAndroidDeviceTokenIsPersistentHashedAndBounded(t *testing.T) {
	t.Parallel()
	path := t.TempDir() + "/android-devices.json"
	store, err := newAndroidDeviceStore(path)
	if err != nil {
		t.Fatal(err)
	}
	tokens := make([]string, 0, androidMaximumDevices)
	for index := range androidMaximumDevices {
		token, deviceID, err := store.issue("reader", "Android device")
		if err != nil || token == "" || deviceID == "" {
			t.Fatalf("index=%d token=%q device=%q err=%v", index, token, deviceID, err)
		}
		tokens = append(tokens, token)
	}
	// At the bound the store refuses. Evicting the oldest entry instead would revoke someone's phone without a
	// word: it finds out from its next 401, and nothing in that response says which device was dropped or why.
	if _, _, err := store.issue("reader", "One too many"); err == nil {
		t.Fatal("pairing past the device bound succeeded")
	}
	for index, token := range tokens {
		if _, _, ok := store.authenticate(token); !ok {
			t.Fatalf("device %d was evicted to make room for another", index)
		}
	}
	account, oldest, _ := store.authenticate(tokens[0])
	if err := store.revoke(account, oldest); err != nil {
		t.Fatal(err)
	}
	token, deviceID, err := store.issue("reader", "Pixel")
	if err != nil {
		t.Fatalf("pairing after a device was removed: %v", err)
	}
	if _, _, ok := store.authenticate(tokens[0]); ok {
		t.Fatal("revoked token still authenticates")
	}
	reloaded, err := newAndroidDeviceStore(path)
	if err != nil {
		t.Fatal(err)
	}
	account, authenticatedID, ok := reloaded.authenticate(token)
	if !ok || account != "reader" || authenticatedID != deviceID {
		t.Fatalf("account=%q device=%q authenticated=%v", account, authenticatedID, ok)
	}
}

func TestAndroidDeviceCanRevokeItself(t *testing.T) {
	t.Parallel()
	store, err := newAndroidDeviceStore(t.TempDir() + "/android-devices.json")
	if err != nil {
		t.Fatal(err)
	}
	token, deviceID, err := store.issue("reader", "Android device")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.revoke("reader", deviceID); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := store.authenticate(token); ok {
		t.Fatal("revoked token still authenticates")
	}
}

func TestFailedRevocationKeepsEveryDeviceInOrder(t *testing.T) {
	t.Parallel()
	for _, target := range []int{0, 1, 2} {
		store, err := newAndroidDeviceStore(t.TempDir() + "/android-devices.json")
		if err != nil {
			t.Fatal(err)
		}
		var ids, tokens []string
		for _, name := range []string{"A", "B", "C"} {
			token, id, err := store.issue("reader", name)
			if err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
			tokens = append(tokens, token)
		}
		blocker := t.TempDir() + "/file"
		if err := os.WriteFile(blocker, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		store.path = blocker + "/android-devices.json" // the parent is a file, so saving fails
		if err := store.revoke("reader", ids[target]); err == nil {
			t.Fatal("revocation reported success although saving failed")
		}
		got := store.devices.Accounts["reader"]
		if len(got) != 3 || got[0].ID != ids[0] || got[1].ID != ids[1] || got[2].ID != ids[2] {
			t.Fatalf("target %d: devices after failed revoke = %+v", target, got)
		}
		// The index has to roll back with the slice, or a failed revocation authenticates nothing while still
		// listing the device.
		for index, token := range tokens {
			if _, _, ok := store.authenticate(token); !ok {
				t.Fatalf("target %d: device %d stopped authenticating after a failed revoke", target, index)
			}
		}
	}
}
