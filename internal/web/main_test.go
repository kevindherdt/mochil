package web

import (
	"os"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"mochil/internal/accounts"
)

// Server tests create and sign in accounts constantly. A cheap bcrypt cost
// keeps them from spending most of their time in password hashing; nothing in
// the server itself can lower the cost this way.
func TestMain(m *testing.M) {
	restore := accounts.UseTestPasswordCost(bcrypt.MinCost)
	code := m.Run()
	restore()
	os.Exit(code)
}
