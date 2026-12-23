package bootstrap

import (
	"bytes"
	"context"
	"testing"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	local "eventsalsa.dev/encryption/kek/local"
)

func cryptoTestConfig() Config {
	key := func(seed byte) []byte {
		out := make([]byte, 32)
		for i := range out {
			out[i] = seed + byte(i)
		}
		return out
	}
	return Config{
		ReceptionKEKID:        "reception-kek-v1",
		ReceptionMasterKey:    key(1),
		ConsultationKEKID:     "consultation-kek-v1",
		ConsultationMasterKey: key(2),
		TransitKEKID:          "reception-consultation-transit",
		TransitMasterKey:      key(3),
	}
}

func TestNewCryptoStackMountsHistoricalTransitKEK(t *testing.T) {
	cfg := cryptoTestConfig()
	historicalID := "reception-consultation-transit-v1"
	historicalKey := bytes.Repeat([]byte{42}, 32)
	cfg.TransitHistoricalKeys = map[string][]byte{historicalID: historicalKey}

	stack, cleanup, err := newCryptoStack(cfg)
	if err != nil {
		t.Fatalf("newCryptoStack: %v", err)
	}
	defer cleanup()

	ctx := context.Background()
	aad := []byte("historical-transit-aad")
	oldKeyring, err := local.NewKeyringFromMap(map[string][]byte{historicalID: historicalKey}, historicalID)
	if err != nil {
		t.Fatalf("historical keyring: %v", err)
	}
	oldEnv := envelope.New(oldKeyring, aesgcm.New())
	blob, err := oldEnv.Seal(ctx, []byte("sealed profile"), aad)
	if err != nil {
		t.Fatalf("seal historical: %v", err)
	}
	if blob.KEKID != historicalID {
		t.Fatalf("historical blob KEKID = %q, want %q", blob.KEKID, historicalID)
	}
	opened, err := stack.transitEnv.Open(ctx, blob, aad)
	if err != nil {
		t.Fatalf("open historical transit blob: %v", err)
	}
	if string(opened) != "sealed profile" {
		t.Fatalf("opened plaintext = %q", string(opened))
	}

	activeBlob, err := stack.transitEnv.Seal(ctx, []byte("new profile"), aad)
	if err != nil {
		t.Fatalf("seal active: %v", err)
	}
	if activeBlob.KEKID != cfg.TransitKEKID {
		t.Fatalf("active blob KEKID = %q, want %q", activeBlob.KEKID, cfg.TransitKEKID)
	}
}

func TestNewCryptoStackUsesInjectedKeyrings(t *testing.T) {
	cfg := cryptoTestConfig()
	receptionKeyring, err := local.NewKeyringFromMap(map[string][]byte{"kms-reception": bytes.Repeat([]byte{7}, 32)}, "kms-reception")
	if err != nil {
		t.Fatalf("reception keyring: %v", err)
	}
	consultationKeyring, err := local.NewKeyringFromMap(map[string][]byte{"kms-consultation": bytes.Repeat([]byte{8}, 32)}, "kms-consultation")
	if err != nil {
		t.Fatalf("consultation keyring: %v", err)
	}
	transitKeyring, err := local.NewKeyringFromMap(map[string][]byte{"kms-transit": bytes.Repeat([]byte{9}, 32)}, "kms-transit")
	if err != nil {
		t.Fatalf("transit keyring: %v", err)
	}
	cfg.ReceptionKeyring = receptionKeyring
	cfg.ConsultationKeyring = consultationKeyring
	cfg.TransitKeyring = transitKeyring
	cfg.TransitHistoricalKeys = map[string][]byte{"ignored": bytes.Repeat([]byte{1}, 32)}

	stack, cleanup, err := newCryptoStack(cfg)
	if err != nil {
		t.Fatalf("newCryptoStack: %v", err)
	}
	defer cleanup()

	ctx := context.Background()
	aad := []byte("injected-keyring-aad")
	if stack.receptionEnv == nil || stack.consultationEnv == nil || stack.transitEnv == nil {
		t.Fatal("missing crypto env")
	}
	transitBlob, err := stack.transitEnv.Seal(ctx, []byte("transit"), aad)
	if err != nil {
		t.Fatalf("seal with injected transit keyring: %v", err)
	}
	if transitBlob.KEKID != "kms-transit" {
		t.Fatalf("injected transit KEKID = %q, want kms-transit", transitBlob.KEKID)
	}
	receptionBlob, err := stack.receptionEnv.Seal(ctx, []byte("reception"), aad)
	if err != nil {
		t.Fatalf("seal with injected reception keyring: %v", err)
	}
	if receptionBlob.KEKID != "kms-reception" {
		t.Fatalf("injected reception KEKID = %q, want kms-reception", receptionBlob.KEKID)
	}
}
