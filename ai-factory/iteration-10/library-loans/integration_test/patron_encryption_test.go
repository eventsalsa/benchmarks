//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"library-loans/internal/lending/public"
	"library-loans/internal/lending/public/commands"
	"library-loans/internal/lending/public/queries"
)

func TestPatronEncryptionAndErasure(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	patronID := newTestID("patron")
	plainEmail := "Ada.Lovelace@Example.COM"
	plainPhone := "+1-555-0199"

	// Register patron.
	if err := testApp.CommandBus.Dispatch(ctx, commands.RegisterPatronV1{
		PatronID:     patronID,
		FullName:     "Ada Lovelace",
		Email:        plainEmail,
		Phone:        plainPhone,
		RegisteredAt: now,
	}); err != nil {
		t.Fatalf("RegisterPatron: %v", err)
	}

	// Verify DB row stores ciphertext, not plaintext PII.
	var emailCT, phoneCT, emailBidx []byte
	if err := testPool.QueryRow(ctx, `SELECT email_ciphertext, phone_ciphertext, email_bidx FROM patrons WHERE patron_id = $1`, patronID).Scan(&emailCT, &phoneCT, &emailBidx); err != nil {
		t.Fatalf("query raw patron row: %v", err)
	}
	if bytes.Contains(bytes.ToLower(emailCT), []byte("ada.lovelace")) {
		t.Fatalf("email ciphertext contains plaintext email!")
	}
	if bytes.Contains(phoneCT, []byte("555-0199")) {
		t.Fatalf("phone ciphertext contains plaintext phone!")
	}
	if len(emailBidx) == 0 {
		t.Fatalf("expected non-empty email blind index")
	}

	// Read via query.Bus decrypts normalized email & phone.
	view, err := query.Execute[queries.PatronView](ctx, testApp.QueryBus, queries.GetPatronByEmailV1{
		Email: "  ada.lovelace@example.com ",
	})
	if err != nil {
		t.Fatalf("GetPatronByEmail: %v", err)
	}
	if view.PatronID != patronID || view.Email != "ada.lovelace@example.com" || view.Phone != plainPhone {
		t.Fatalf("unexpected patron view: %+v", view)
	}

	// Duplicate email under a new patron ID is rejected.
	err = testApp.CommandBus.Dispatch(ctx, commands.RegisterPatronV1{
		PatronID:     newTestID("patron"),
		FullName:     "Grace Hopper",
		Email:        "ada.lovelace@example.com",
		Phone:        "+1-555-0101",
		RegisteredAt: now,
	})
	if !command.IsRejected(err) || !errors.Is(err, public.ErrEmailAlreadyRegistered) {
		t.Fatalf("expected ErrEmailAlreadyRegistered rejection, got %v", err)
	}

	// Erase patron: destroys DEK, writes tombstone, scrubs ciphertext & email_bidx.
	if err := testApp.CommandBus.Dispatch(ctx, commands.ErasePatronV1{
		PatronID: patronID,
		ErasedAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("ErasePatron: %v", err)
	}

	var erasedStatus string
	var afterEmailCT, afterPhoneCT, afterBidx []byte
	if err := testPool.QueryRow(ctx, `SELECT status, email_ciphertext, phone_ciphertext, email_bidx FROM patrons WHERE patron_id = $1`, patronID).Scan(&erasedStatus, &afterEmailCT, &afterPhoneCT, &afterBidx); err != nil {
		t.Fatalf("query erased patron row: %v", err)
	}
	if erasedStatus != "erased" || afterEmailCT != nil || afterPhoneCT != nil || afterBidx != nil {
		t.Fatalf("expected scrubbed erased row, got status=%s ct=%v/%v bidx=%v", erasedStatus, afterEmailCT, afterPhoneCT, afterBidx)
	}

	// Reading erased patron returns redacted empty strings.
	erasedView, err := query.Execute[queries.PatronView](ctx, testApp.QueryBus, queries.GetPatronV1{PatronID: patronID})
	if err != nil {
		t.Fatalf("GetPatron after erase: %v", err)
	}
	if erasedView.Status != "erased" || erasedView.Email != "" || erasedView.Phone != "" {
		t.Fatalf("expected redacted erased view, got %+v", erasedView)
	}

	// Re-registering the erased patron_id is rejected (tombstone).
	err = testApp.CommandBus.Dispatch(ctx, commands.RegisterPatronV1{
		PatronID:     patronID,
		FullName:     "Ada Resurrect",
		Email:        "new@example.com",
		Phone:        "+1-555-0200",
		RegisteredAt: now.Add(2 * time.Minute),
	})
	if !command.IsRejected(err) || !errors.Is(err, public.ErrPatronKeyDestroyed) {
		t.Fatalf("expected ErrPatronKeyDestroyed rejection, got %v", err)
	}

	// Registering a NEW patron_id with the previously erased email succeeds.
	newID := newTestID("patron")
	if err := testApp.CommandBus.Dispatch(ctx, commands.RegisterPatronV1{
		PatronID:     newID,
		FullName:     "Ada New",
		Email:        "ada.lovelace@example.com",
		Phone:        "+1-555-0300",
		RegisteredAt: now.Add(3 * time.Minute),
	}); err != nil {
		t.Fatalf("expected new patron with reused email to succeed, got %v", err)
	}
}
