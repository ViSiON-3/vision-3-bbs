package user

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// TestNewAccountsHashAtMinCostUnderTest catches a hash site that goes back to
// the production work factor in a test binary, which made the suite spend
// most of its race-detector run inside bcrypt (#1227).
func TestNewAccountsHashAtMinCostUnderTest(t *testing.T) {
	um, err := NewUserManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewUserManager: %v", err)
	}
	added, err := um.AddUser("secret", "Caller", "Real Name", "Somewhere")
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}
	sysop, ok := um.GetUser("Felonius")
	if !ok {
		t.Fatal("default sysop was not created")
	}
	for name, hash := range map[string]string{"default sysop": sysop.PasswordHash, "added user": added.PasswordHash} {
		cost, err := bcrypt.Cost([]byte(hash))
		if err != nil {
			t.Fatalf("%s: bcrypt.Cost: %v", name, err)
		}
		if cost != bcrypt.MinCost {
			t.Errorf("%s hashed at cost %d, want %d", name, cost, bcrypt.MinCost)
		}
	}
	if !um.VerifyPassword("Caller", "secret") {
		t.Error("the added user's password does not verify")
	}
}
