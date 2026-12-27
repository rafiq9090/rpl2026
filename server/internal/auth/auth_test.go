package auth

import "testing"

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("rpl-admin-2026")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !VerifyPassword("rpl-admin-2026", hash) {
		t.Fatalf("VerifyPassword failed for valid password, hash=%s", hash)
	}
	if VerifyPassword("wrong-password", hash) {
		t.Fatalf("VerifyPassword succeeded for wrong password")
	}
}
