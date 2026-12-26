package accounts

import (
	"os"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// The account tests hash many passwords. A cheap bcrypt cost keeps the tests
// fast; TestNewPasswordsUseTheDefaultBcryptCost explicitly switches back to the
// production default and proves new passwords still use it.
func TestMain(m *testing.M) {
	restore := UseTestPasswordCost(bcrypt.MinCost)
	code := m.Run()
	restore()
	os.Exit(code)
}
