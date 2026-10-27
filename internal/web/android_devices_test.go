package web

import "testing"

func TestAndroidDeviceTokenIsPersistentHashedAndBounded(t *testing.T) {
	path := t.TempDir() + "/android-devices.json"
	store, err := newAndroidDeviceStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var firstToken string
	for index := range androidMaximumDevices + 1 {
		token, deviceID, err := store.issue("reader", "Android device")
		if err != nil || token == "" || deviceID == "" {
			t.Fatalf("index=%d token=%q device=%q err=%v", index, token, deviceID, err)
		}
		if index == 0 {
			firstToken = token
		}
	}
	if _, _, ok := store.authenticate(firstToken); ok {
		t.Fatal("oldest device was not evicted at the account bound")
	}
	token, deviceID, err := store.issue("reader", "Pixel")
	if err != nil {
		t.Fatal(err)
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
