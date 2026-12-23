package shared

import "testing"

func TestKioskSecretHashing(t *testing.T) {
	key := []byte("01234567890123456789012345678901")
	secret, err := GenerateKioskSecret()
	if err != nil {
		t.Fatalf("GenerateKioskSecret: %v", err)
	}
	other, err := GenerateKioskSecret()
	if err != nil {
		t.Fatalf("GenerateKioskSecret: %v", err)
	}
	if secret == "" || secret == other {
		t.Fatalf("generated secrets are empty or equal: %q %q", secret, other)
	}
	hash := HashKioskSecret(key, secret)
	if hash == "" || hash == secret {
		t.Fatalf("invalid stored hash %q", hash)
	}
	if !VerifyKioskSecret(key, secret, hash) {
		t.Fatal("expected matching kiosk secret to verify")
	}
	if VerifyKioskSecret(key, other, hash) {
		t.Fatal("expected mismatched kiosk secret to fail")
	}
	if VerifyKioskSecret(key, secret, HashKioskSecret([]byte("different-key-0123456789012345"), secret)) {
		t.Fatal("expected different HMAC key to fail")
	}
}
