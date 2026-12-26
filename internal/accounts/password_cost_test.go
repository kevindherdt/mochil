package accounts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// New passwords in production must keep bcrypt.DefaultCost so stored hashes
// resist offline guessing. Cost zero selects the production path here rather
// than a test override.
func TestNewPasswordsUseTheDefaultBcryptCost(t *testing.T) {
	restore := UseTestPasswordCost(0)
	defer restore()
	path := filepath.Join(t.TempDir(), "accounts.json")
	store, err := Open(path, "owner", "owner password")
	if err != nil {
		t.Fatal(err)
	}
	reader, err := store.Create("reader", "reader password", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ResetPassword(reader.ID, "a new reader password"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved state
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Accounts) != 2 {
		t.Fatalf("saved accounts = %d, want 2", len(saved.Accounts))
	}
	for _, account := range saved.Accounts {
		cost, err := bcrypt.Cost([]byte(account.PasswordHash))
		if err != nil {
			t.Fatalf("account %q hash: %v", account.Username, err)
		}
		if cost != bcrypt.DefaultCost {
			t.Fatalf("account %q password cost = %d, want the default %d", account.Username, cost, bcrypt.DefaultCost)
		}
	}
}

// A hash created at the production default cost still authenticates while
// tests hash new passwords with a cheaper cost.
func TestExistingDefaultCostHashKeepsWorkingWithCheapTestCost(t *testing.T) {
	restore := UseTestPasswordCost(0)
	path := filepath.Join(t.TempDir(), "accounts.json")
	store, err := Open(path, "owner", "owner password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create("reader", "reader password", RoleUser); err != nil {
		t.Fatal(err)
	}
	restore()
	if _, err := store.Authenticate("owner", "owner password"); err != nil {
		t.Fatalf("existing default-cost hash stopped working: %v", err)
	}
	if _, err := store.Authenticate("reader", "reader password"); err != nil {
		t.Fatalf("existing default-cost hash stopped working: %v", err)
	}
}
