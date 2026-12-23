//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type patronRow struct {
	FullName        string
	EmailCiphertext []byte
	PhoneCiphertext []byte
	EmailBidx       *string
	EmailKeyVersion *int32
	PhoneKeyVersion *int32
	ContactErased   bool
}

func loadPatronRow(t *testing.T, patronID string) patronRow {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect DB: %v", err)
	}
	defer conn.Close(ctx)
	var row patronRow
	err = conn.QueryRow(ctx, `
		SELECT full_name, email_ciphertext, phone_ciphertext, email_bidx,
		       email_key_version, phone_key_version, contact_erased
		FROM patrons WHERE patron_id = $1::uuid`, patronID,
	).Scan(&row.FullName, &row.EmailCiphertext, &row.PhoneCiphertext, &row.EmailBidx, &row.EmailKeyVersion, &row.PhoneKeyVersion, &row.ContactErased)
	if err != nil {
		t.Fatalf("load patron row: %v", err)
	}
	return row
}

func TestPatronContactEncryptedAtRestAndErasedWithCryptoShredding(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	email := "encrypted.patron@example.com"
	phone := "+1 555 012 3456"
	setupPatron(t, app, patronID, "Encrypted Patron", email, phone, time.Date(2026, 5, 2, 11, 0, 0, 0, time.UTC))

	row := loadPatronRow(t, patronID)
	if row.ContactErased {
		t.Fatal("new patron must not be erased")
	}
	if len(row.EmailCiphertext) == 0 || len(row.PhoneCiphertext) == 0 {
		t.Fatalf("expected encrypted contact ciphertext, got email=%d phone=%d bytes", len(row.EmailCiphertext), len(row.PhoneCiphertext))
	}
	if bytes.Equal(row.EmailCiphertext, []byte(email)) || bytes.Contains(row.EmailCiphertext, []byte(email)) {
		t.Fatal("email ciphertext must not contain plaintext email")
	}
	if bytes.Equal(row.PhoneCiphertext, []byte(phone)) || bytes.Contains(row.PhoneCiphertext, []byte(phone)) {
		t.Fatal("phone ciphertext must not contain plaintext phone")
	}
	if row.EmailBidx == nil || *row.EmailBidx == "" {
		t.Fatal("expected non-empty email blind index")
	}
	if strings.Contains(strings.ToLower(*row.EmailBidx), strings.ToLower(email)) {
		t.Fatal("blind index must not contain plaintext email")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect DB: %v", err)
	}
	var activeKeys int
	if err := conn.QueryRow(ctx, `
		SELECT COUNT(*) FROM infrastructure.encryption_keys
		WHERE scope = 'patron_contact' AND scope_id = $1 AND revoked_at IS NULL`, patronID,
	).Scan(&activeKeys); err != nil {
		t.Fatalf("count active keys: %v", err)
	}
	if activeKeys != 1 {
		t.Fatalf("expected one active patron contact key, got %d", activeKeys)
	}

	erasedAt := time.Date(2026, 5, 3, 12, 0, 0, 0, time.UTC)
	status, body := app.requestJSON(context.Background(), "DELETE", erasePatronContactPath(patronID, erasedAt), tokenLibrarian, nil)
	if status != 204 {
		t.Fatalf("erase status=%d body=%v", status, body)
	}
	erased := loadPatronRow(t, patronID)
	if !erased.ContactErased || erased.FullName != "Encrypted Patron" {
		t.Fatalf("unexpected erased row metadata: %+v", erased)
	}
	if len(erased.EmailCiphertext) != 0 || len(erased.PhoneCiphertext) != 0 || erased.EmailBidx != nil || erased.EmailKeyVersion != nil || erased.PhoneKeyVersion != nil {
		t.Fatalf("erased patron must null ciphertext, key versions, and blind index: %+v", erased)
	}
	var tombstoneCount int
	if err := conn.QueryRow(ctx, `
		SELECT COUNT(*) FROM infrastructure.encryption_keys_tombstones
		WHERE scope = 'patron_contact' AND scope_id = $1`, patronID,
	).Scan(&tombstoneCount); err != nil {
		t.Fatalf("count key tombstones: %v", err)
	}
	if tombstoneCount != 1 {
		t.Fatalf("expected crypto-shredding tombstone, got %d", tombstoneCount)
	}
	if err := conn.QueryRow(ctx, `
		SELECT COUNT(*) FROM infrastructure.encryption_keys
		WHERE scope = 'patron_contact' AND scope_id = $1 AND revoked_at IS NULL`, patronID,
	).Scan(&activeKeys); err != nil {
		t.Fatalf("count active keys after erasure: %v", err)
	}
	if activeKeys != 0 {
		t.Fatalf("expected no active key after erasure, got %d", activeKeys)
	}

	status, patron := app.requestJSON(context.Background(), "GET", "/v1/patrons/"+patronID, tokenLibrarian, nil)
	if status != 200 || patron["contact_erased"] != true || patron["email"] != "" || patron["phone"] != "" {
		t.Fatalf("erased patron read: status=%d body=%v", status, patron)
	}
	status, lookup := app.requestJSON(context.Background(), "GET", "/v1/patrons?email="+url.QueryEscape(email), tokenLibrarian, nil)
	if status != 200 {
		t.Fatalf("erased email lookup status=%d body=%v", status, lookup)
	}
	if items, _ := lookup["items"].([]any); len(items) != 0 {
		t.Fatalf("erased patron must not be lookupable by email: %v", lookup)
	}
	status, body = app.requestJSON(context.Background(), "PUT", "/v1/patrons/"+patronID+"/contact", tokenLibrarian, map[string]any{
		"email": "revived@example.com",
		"phone": "+1 555 012 3457",
	})
	if status != 409 {
		t.Fatalf("update after erasure must be rejected: status=%d body=%v", status, body)
	}
}

func TestErasedPatronKeepsHistoryAndNoPIILeavesPatronStore(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	loanID := uuid.NewString()
	fullName := "History Retained Patron"
	email := "history.retained@example.com"
	phone := "+1 555 013 5790"
	checkedOutAt := time.Date(2026, 5, 3, 9, 0, 0, 0, time.UTC)
	dueAt := checkedOutAt.Add(14 * 24 * time.Hour)

	setupPatron(t, app, patronID, fullName, email, phone, checkedOutAt.Add(-48*time.Hour))
	setupCopy(t, app, copyID, "History Copy", nil, checkedOutAt.Add(-24*time.Hour))
	setupActiveLoan(t, app, loanID, copyID, patronID, checkedOutAt, dueAt)

	status, body := app.requestJSON(context.Background(), "POST", "/v1/loans/"+loanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "damaged",
		"returned_at": dueAt.Add(25 * time.Hour).Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, copyID, "quarantined")
	waitAuditCount(t, app, loanID, 1)
	waitLateFee(t, app, loanID, true)
	app.awaitContract(t, loanReturnedContract, 1)
	app.awaitContract(t, lateFeeContract, 1)

	erasedAt := dueAt.Add(48 * time.Hour)
	status, body = app.requestJSON(context.Background(), "DELETE", erasePatronContactPath(patronID, erasedAt), tokenLibrarian, nil)
	if status != 204 {
		t.Fatalf("erase status=%d body=%v", status, body)
	}

	status, loan := app.requestJSON(context.Background(), "GET", "/v1/loans/"+loanID, tokenLibrarian, nil)
	if status != 200 || loan["patron_id"] != patronID || loan["status"] != "returned" {
		t.Fatalf("loan history after erasure: status=%d body=%v", status, loan)
	}
	status, fee := app.requestJSON(context.Background(), "GET", "/v1/loans/"+loanID+"/late-fee", tokenLibrarian, nil)
	if status != 200 || fee["patron_id"] != patronID || mustInt(t, fee["amount_cents"]) != 100 {
		t.Fatalf("late fee history after erasure: status=%d body=%v", status, fee)
	}
	auditStatus, auditRaw := app.request(context.Background(), "GET", "/v1/audit/returns?loan_id="+url.QueryEscape(loanID), tokenLibrarian, nil)
	if auditStatus != 200 {
		t.Fatalf("audit history after erasure: status=%d body=%s", auditStatus, auditRaw)
	}
	var auditList struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(auditRaw, &auditList); err != nil {
		t.Fatalf("decode audit list: %v", err)
	}
	if len(auditList.Items) != 1 || auditList.Items[0]["patron_id"] != patronID || auditList.Items[0]["copy_id"] != copyID || auditList.Items[0]["condition"] != "damaged" {
		t.Fatalf("unexpected audit list after erasure: %s", auditRaw)
	}
	for _, forbidden := range []string{fullName, email, phone} {
		if bytes.Contains(auditRaw, []byte(forbidden)) {
			t.Fatalf("audit API response leaked %q", forbidden)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect DB: %v", err)
	}
	defer conn.Close(ctx)

	rows, err := conn.Query(ctx, `SELECT uuid, payload, metadata::text FROM outbox_messages`)
	if err != nil {
		t.Fatalf("query outbox rows: %v", err)
	}
	type outboxRow struct {
		uuid    string
		payload []byte
		meta    string
	}
	var outboxRows []outboxRow
	for rows.Next() {
		var row outboxRow
		if err := rows.Scan(&row.uuid, &row.payload, &row.meta); err != nil {
			rows.Close()
			t.Fatalf("scan outbox row: %v", err)
		}
		outboxRows = append(outboxRows, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate outbox rows: %v", err)
	}
	rows.Close()
	if len(outboxRows) == 0 {
		t.Fatal("expected outbox rows for loan events and contracts")
	}
	for _, row := range outboxRows {
		for _, forbidden := range []string{fullName, email, phone} {
			if bytes.Contains(row.payload, []byte(forbidden)) || strings.Contains(row.meta, forbidden) {
				t.Fatalf("outbox row %s leaked %q", row.uuid, forbidden)
			}
		}
		var envelope struct {
			DestinationTopic string            `json:"destination_topic"`
			Metadata         map[string]string `json:"metadata"`
		}
		if err := json.Unmarshal(row.payload, &envelope); err != nil {
			t.Fatalf("decode outbox envelope %s: %v", row.uuid, err)
		}
		if strings.Contains(envelope.DestinationTopic, "Patron") {
			t.Fatalf("patron contact event must not be written to outbox: %s", envelope.DestinationTopic)
		}
		for key, value := range envelope.Metadata {
			for _, forbidden := range []string{fullName, email, phone} {
				if strings.Contains(key, forbidden) || strings.Contains(value, forbidden) {
					t.Fatalf("outbox envelope metadata %s leaked %q", row.uuid, forbidden)
				}
			}
			if value == "PatronRegistered" || value == "PatronContactUpdated" || value == "PatronContactErased" {
				t.Fatalf("patron contact event must not be written to outbox: %s", value)
			}
		}
	}

	for _, contract := range app.publishedSnapshot() {
		assertNoContactPII(t, contract, fullName, email, phone)
	}

	var auditRow string
	if err := conn.QueryRow(ctx, `
		SELECT row_to_json(a)::text FROM (
			SELECT loan_id::text, copy_id::text, patron_id::text, returned_at::text, condition, overdue_days, late_fee_cents
			FROM return_audit_entries WHERE loan_id = $1::uuid
		) a`, loanID,
	).Scan(&auditRow); err != nil {
		t.Fatalf("load audit row: %v", err)
	}
	for _, forbidden := range []string{fullName, email, phone} {
		if strings.Contains(auditRow, forbidden) {
			t.Fatalf("return audit row leaked %q: %s", forbidden, auditRow)
		}
	}
}
