package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strconv"
	"testing"
	"time"
)

func testWebhookSignature(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}

func TestWebhookVerifierClockSkewAndSignature(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	verifier, err := NewWebhookVerifier([]byte("secret"), 300*time.Second, func() time.Time { return now })
	if err != nil {
		t.Fatalf("NewWebhookVerifier: %v", err)
	}
	body := []byte(`{"ok":true}`)

	t.Run("accepts timestamp within tolerance", func(t *testing.T) {
		for _, offset := range []time.Duration{-300 * time.Second, 0, 300 * time.Second} {
			timestamp := strconv.FormatInt(now.Add(offset).Unix(), 10)
			if err := verifier.Verify(timestamp, testWebhookSignature("secret", timestamp, body), body); err != nil {
				t.Fatalf("offset %s rejected: %v", offset, err)
			}
		}
	})

	t.Run("rejects timestamp outside tolerance", func(t *testing.T) {
		for _, offset := range []time.Duration{-301 * time.Second, 301 * time.Second} {
			timestamp := strconv.FormatInt(now.Add(offset).Unix(), 10)
			if err := verifier.Verify(timestamp, testWebhookSignature("secret", timestamp, body), body); err == nil {
				t.Fatalf("offset %s accepted", offset)
			}
		}
	})

	t.Run("rejects extreme timestamps without overflow", func(t *testing.T) {
		for _, value := range []int64{math.MaxInt64, maxWebhookUnixSeconds + 1} {
			timestamp := strconv.FormatInt(value, 10)
			if err := verifier.Verify(timestamp, testWebhookSignature("secret", timestamp, body), body); err == nil {
				t.Fatalf("extreme timestamp %d accepted", value)
			}
		}
	})

	t.Run("rejects wrong secret with valid length signature", func(t *testing.T) {
		timestamp := strconv.FormatInt(now.Unix(), 10)
		if err := verifier.Verify(timestamp, testWebhookSignature("wrong-secret", timestamp, body), body); err == nil {
			t.Fatal("signature with wrong secret accepted")
		}
	})

	t.Run("rejects malformed inputs", func(t *testing.T) {
		timestamp := strconv.FormatInt(now.Unix(), 10)
		for _, sig := range []string{"", "v2=00", "v1=deadbeef", "v1=" + hex.EncodeToString(make([]byte, sha256.Size))} {
			if err := verifier.Verify(timestamp, sig, body); err == nil {
				t.Fatalf("malformed signature %q accepted", sig)
			}
		}
		for _, ts := range []string{"", "not-a-number", "0", "-1"} {
			if err := verifier.Verify(ts, testWebhookSignature("secret", ts, body), body); err == nil {
				t.Fatalf("invalid timestamp %q accepted", ts)
			}
		}
	})
}
