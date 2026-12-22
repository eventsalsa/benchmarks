//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/messaging"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/public/events"
)

type forwarderEnvelope struct {
	DestinationTopic string            `json:"destination_topic"`
	UUID             string            `json:"uuid"`
	Payload          []byte            `json:"payload"`
	Metadata         map[string]string `json:"metadata"`
}

type outboxRow struct {
	Raw      []byte
	Envelope forwarderEnvelope
}

func readOutboxRows(t *testing.T) []outboxRow {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := testApp.Pool.Query(ctx, `SELECT payload FROM outbox_messages ORDER BY "offset"`)
	if err != nil {
		t.Fatalf("query outbox_messages: %v", err)
	}
	defer rows.Close()
	var out []outboxRow
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatalf("scan outbox payload: %v", err)
		}
		var envelope forwarderEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("unmarshal forwarder envelope %s: %v", string(raw), err)
		}
		out = append(out, outboxRow{Raw: raw, Envelope: envelope})
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate outbox_messages: %v", err)
	}
	return out
}

func findOutboxRow(t *testing.T, rows []outboxRow, destinationTopic string) outboxRow {
	t.Helper()
	for _, row := range rows {
		if row.Envelope.DestinationTopic == destinationTopic {
			return row
		}
	}
	t.Fatalf("outbox row for topic %s not found among %d row(s)", destinationTopic, len(rows))
	return outboxRow{}
}

func TestReturnLateAndAssessFeeScenario(t *testing.T) {
	resetDB(t)

	copyID := newUUID()
	const (
		dailyFee         int64 = 150
		maxLoanDays      int64 = 2
		checkoutRef            = "secret-checkout-ref-late-1"
		returnRef              = "secret-return-ref-late-1"
		expectedFeeCents       = dailyFee
	)
	mustRegisterCopy(t, copyID, "isbn-late", "Late Return Book", dailyFee, maxLoanDays)
	mustCheckoutCopy(t, copyID, patronAToken, checkoutRef, testBaseTime)

	dueAt := testBaseTime.Add(time.Duration(maxLoanDays) * 24 * time.Hour)
	returnedAt := dueAt.Add(time.Hour)
	status, raw := doReturnCopy(t, patronAToken, flowReturnLateAndFee, copyID, returnCopyBody{
		ReturnRef:  returnRef,
		ReturnedAt: &returnedAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/returns", status, http.StatusOK, raw)
	returnedEntry := decodeJSON[catalogEntryBody](t, raw)
	if returnedEntry.Status != "available" {
		t.Fatalf("late return status = %q, want available", returnedEntry.Status)
	}

	fees := waitForLateFees(t, 1)
	fee := fees[0]
	wantFeeID := domain.DeriveLateFeeID(copyID, returnRef)
	if fee.FeeID != wantFeeID {
		t.Fatalf("late fee id = %q, want deterministic %q", fee.FeeID, wantFeeID)
	}
	if fee.CopyID != copyID || fee.PatronID != patronAID || fee.ReturnRef != returnRef {
		t.Fatalf("late fee identifiers = %+v", fee)
	}
	if fee.DaysLate != 1 || fee.AmountCents != expectedFeeCents {
		t.Fatalf("late fee days/amount = %d/%d, want 1/%d", fee.DaysLate, fee.AmountCents, expectedFeeCents)
	}
	if fee.AssessedAt.IsZero() {
		t.Fatalf("late fee assessed_at is zero")
	}

	status, raw = doGetLateFee(t, patronAToken, wantFeeID)
	expectStatus(t, http.MethodGet, "/v1/late-fees/"+wantFeeID, status, http.StatusOK, raw)
	fetched := decodeJSON[lateFeeBody](t, raw)
	if fetched.FeeID != fee.FeeID || fetched.CopyID != fee.CopyID || fetched.PatronID != fee.PatronID ||
		fetched.ReturnRef != fee.ReturnRef || fetched.DaysLate != fee.DaysLate ||
		fetched.AmountCents != fee.AmountCents || !fetched.AssessedAt.Equal(fee.AssessedAt) {
		t.Fatalf("get late fee = %+v, want %+v", fetched, fee)
	}

	status, raw = doGetLateFee(t, patronAToken, newUUID())
	expectProblem(t, raw, http.StatusNotFound, status, "late_fee_not_found")

	rows := readOutboxRows(t)
	registeredRow := findOutboxRow(t, rows, events.CopyRegisteredV1)
	checkPlaintextContractMetadata(t, registeredRow)

	var registered events.CopyRegistered
	if err := proto.Unmarshal(registeredRow.Envelope.Payload, &registered); err != nil {
		t.Fatalf("decode plaintext CopyRegistered outbox payload: %v", err)
	}
	if registered.GetCopyId() != copyID || registered.GetIsbn() != "isbn-late" || registered.GetTitle() != "Late Return Book" {
		t.Fatalf("CopyRegistered contract = %+v", &registered)
	}
	if registered.GetDailyLateFeeCents() != dailyFee || registered.GetMaxLoanDays() != maxLoanDays {
		t.Fatalf("CopyRegistered fee/days = %d/%d", registered.GetDailyLateFeeCents(), registered.GetMaxLoanDays())
	}

	lateRow := findOutboxRow(t, rows, events.LoanReturnedLateV1)
	checkEncryptedContractMetadata(t, lateRow, patronAID)

	if strings.Contains(string(lateRow.Raw), returnRef) || strings.Contains(string(lateRow.Raw), checkoutRef) {
		t.Fatalf("encrypted outbox row leaked plaintext identifiers: %s", string(lateRow.Raw))
	}
	if bytes.Contains(lateRow.Envelope.Payload, []byte(returnRef)) || bytes.Contains(lateRow.Envelope.Payload, []byte(checkoutRef)) {
		t.Fatalf("ciphertext payload contains plaintext identifiers")
	}
	if bytes.Contains(lateRow.Envelope.Payload, []byte("Late Return Book")) {
		t.Fatalf("ciphertext payload contains plaintext title")
	}

	keyVersion, err := strconv.Atoi(lateRow.Envelope.Metadata[messaging.MetaEncKeyVersion])
	if err != nil || keyVersion <= 0 {
		t.Fatalf("invalid %s=%q: %v", messaging.MetaEncKeyVersion, lateRow.Envelope.Metadata[messaging.MetaEncKeyVersion], err)
	}
	aad, err := messaging.BuildAAD(lateRow.Envelope.UUID, events.LoanReturnedLateV1, traceBC)
	if err != nil {
		t.Fatalf("build AAD for outbox row: %v", err)
	}
	plaintext, err := testApp.Crypto.DecryptEntity(
		context.Background(),
		persistence.EntityScopePatron,
		patronAID,
		keyVersion,
		lateRow.Envelope.Payload,
		aad,
	)
	if err != nil {
		t.Fatalf("decrypt outbox payload with BuildAAD: %v", err)
	}
	var wire events.LoanReturnedLate
	if err := proto.Unmarshal(plaintext, &wire); err != nil {
		t.Fatalf("decode decrypted LoanReturnedLate contract: %v", err)
	}
	if wire.GetCopyId() != copyID || wire.GetPatronId() != patronAID {
		t.Fatalf("LoanReturnedLate contract ids = %s/%s", wire.GetCopyId(), wire.GetPatronId())
	}
	if wire.GetCheckoutRef() != checkoutRef || wire.GetReturnRef() != returnRef {
		t.Fatalf("LoanReturnedLate contract refs = %s/%s", wire.GetCheckoutRef(), wire.GetReturnRef())
	}
	if wire.GetDaysLate() != 1 || wire.GetFeeCents() != expectedFeeCents {
		t.Fatalf("LoanReturnedLate contract days/fee = %d/%d", wire.GetDaysLate(), wire.GetFeeCents())
	}
	if !wire.GetReturnedAt().AsTime().Equal(returnedAt) || !wire.GetDueAt().AsTime().Equal(dueAt) {
		t.Fatalf("LoanReturnedLate contract timestamps = %v/%v, want %v/%v", wire.GetReturnedAt().AsTime(), wire.GetDueAt().AsTime(), returnedAt, dueAt)
	}
}

func checkPlaintextContractMetadata(t *testing.T, row outboxRow) {
	t.Helper()
	meta := row.Envelope.Metadata
	if meta[messaging.MetaKind] != string(messaging.KindEvent) {
		t.Fatalf("%s = %q, want event", messaging.MetaKind, meta[messaging.MetaKind])
	}
	if meta[messaging.MetaScope] != string(messaging.ScopeContract) {
		t.Fatalf("%s = %q, want contract", messaging.MetaScope, meta[messaging.MetaScope])
	}
	if meta[messaging.MetaType] != events.CopyRegisteredV1 {
		t.Fatalf("%s = %q, want %q", messaging.MetaType, meta[messaging.MetaType], events.CopyRegisteredV1)
	}
	if meta[messaging.MetaBC] != traceBC {
		t.Fatalf("%s = %q, want %q", messaging.MetaBC, meta[messaging.MetaBC], traceBC)
	}
	if meta[messaging.MetaContentType] != string(messaging.ContentTypeProtobuf) {
		t.Fatalf("%s = %q, want protobuf", messaging.MetaContentType, meta[messaging.MetaContentType])
	}
	if meta[messaging.MetaEncryption] != string(messaging.EncryptionNone) {
		t.Fatalf("%s = %q, want none", messaging.MetaEncryption, meta[messaging.MetaEncryption])
	}
	for _, key := range []string{
		messaging.MetaEncVersion,
		messaging.MetaEncScope,
		messaging.MetaEncScopeID,
		messaging.MetaEncKeyVersion,
	} {
		if meta[key] != "" {
			t.Fatalf("plaintext contract unexpectedly carries %s=%q", key, meta[key])
		}
	}
	if meta[messaging.MetaEventID] != row.Envelope.UUID || meta[messaging.MetaEventID] == "" {
		t.Fatalf("%s = %q, envelope uuid = %q", messaging.MetaEventID, meta[messaging.MetaEventID], row.Envelope.UUID)
	}
	if strings.TrimSpace(meta[messaging.MetaTraceID]) == "" {
		t.Fatalf("%s must be populated", messaging.MetaTraceID)
	}
	if strings.TrimSpace(meta[messaging.MetaCausationID]) == "" {
		t.Fatalf("%s must be populated", messaging.MetaCausationID)
	}
}

func checkEncryptedContractMetadata(t *testing.T, row outboxRow, patronID string) {
	t.Helper()
	meta := row.Envelope.Metadata
	if meta[messaging.MetaKind] != string(messaging.KindEvent) {
		t.Fatalf("%s = %q, want event", messaging.MetaKind, meta[messaging.MetaKind])
	}
	if meta[messaging.MetaScope] != string(messaging.ScopeContract) {
		t.Fatalf("%s = %q, want contract", messaging.MetaScope, meta[messaging.MetaScope])
	}
	if meta[messaging.MetaType] != events.LoanReturnedLateV1 {
		t.Fatalf("%s = %q, want %q", messaging.MetaType, meta[messaging.MetaType], events.LoanReturnedLateV1)
	}
	if meta[messaging.MetaBC] != traceBC {
		t.Fatalf("%s = %q, want %q", messaging.MetaBC, meta[messaging.MetaBC], traceBC)
	}
	if meta[messaging.MetaContentType] != string(messaging.ContentTypeProtobuf) {
		t.Fatalf("%s = %q, want protobuf", messaging.MetaContentType, meta[messaging.MetaContentType])
	}
	if meta[messaging.MetaEncryption] != string(messaging.EncryptionEntity) {
		t.Fatalf("%s = %q, want entity", messaging.MetaEncryption, meta[messaging.MetaEncryption])
	}
	if meta[messaging.MetaEncVersion] != "1" {
		t.Fatalf("%s = %q, want 1", messaging.MetaEncVersion, meta[messaging.MetaEncVersion])
	}
	if meta[messaging.MetaEncScope] != persistence.EntityScopePatron {
		t.Fatalf("%s = %q, want %q", messaging.MetaEncScope, meta[messaging.MetaEncScope], persistence.EntityScopePatron)
	}
	if meta[messaging.MetaEncScopeID] != patronID {
		t.Fatalf("%s = %q, want %q", messaging.MetaEncScopeID, meta[messaging.MetaEncScopeID], patronID)
	}
	if strings.TrimSpace(meta[messaging.MetaEncKeyVersion]) == "" {
		t.Fatalf("%s must be populated", messaging.MetaEncKeyVersion)
	}
	if meta[messaging.MetaEventID] != row.Envelope.UUID || meta[messaging.MetaEventID] == "" {
		t.Fatalf("%s = %q, envelope uuid = %q", messaging.MetaEventID, meta[messaging.MetaEventID], row.Envelope.UUID)
	}
	if strings.TrimSpace(meta[messaging.MetaTraceID]) == "" {
		t.Fatalf("%s must be populated", messaging.MetaTraceID)
	}
	if strings.TrimSpace(meta[messaging.MetaCausationID]) == "" {
		t.Fatalf("%s must be populated", messaging.MetaCausationID)
	}
}

func TestErrKeyDestroyedSkipsCleanly(t *testing.T) {
	resetDB(t)
	drainPoisonChannel()

	patronID := newUUID()
	eventID := newUUID()
	copyID := newUUID()
	returnRef := "destroyed-skip-ref"
	plaintext, err := proto.Marshal(&events.LoanReturnedLate{
		CopyId:      copyID,
		PatronId:    patronID,
		CheckoutRef: "destroyed-checkout-ref",
		ReturnRef:   returnRef,
		ReturnedAt:  timestamppb.New(testBaseTime.Add(time.Hour)),
		DueAt:       timestamppb.New(testBaseTime),
		DaysLate:    2,
		FeeCents:    250,
	})
	if err != nil {
		t.Fatalf("marshal late return contract: %v", err)
	}
	aad, err := messaging.BuildAAD(eventID, events.LoanReturnedLateV1, traceBC)
	if err != nil {
		t.Fatalf("build AAD: %v", err)
	}
	ciphertext, keyVersion := encryptEntityForTest(
		t,
		persistence.EntityScopePatron,
		patronID,
		plaintext,
		aad,
	)
	if err := testApp.DestroyPatronKeys(context.Background(), patronID); err != nil {
		t.Fatalf("destroy patron keys: %v", err)
	}
	testApp.InvalidateKeyCache()

	meta := map[string]string{}
	if err := (messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        events.LoanReturnedLateV1,
		BC:          traceBC,
		ContentType: messaging.ContentTypeProtobuf,
		EventID:     eventID,
		Encryption:  messaging.EncryptionEntity,
		Enc: messaging.EncryptionHeader{
			Version:    "1",
			Scope:      persistence.EntityScopePatron,
			ScopeID:    patronID,
			KeyVersion: keyVersion,
		},
	}).ApplyToMap(meta); err != nil {
		t.Fatalf("stamp envelope metadata: %v", err)
	}
	publishDirect(t, eventID, ciphertext, meta)

	time.Sleep(600 * time.Millisecond)

	select {
	case poison := <-testPoisonCh:
		poison.Ack()
		t.Fatalf("destroyed-key message was poisoned instead of skipped: uuid=%s metadata=%v", poison.UUID, poison.Metadata)
	default:
	}
	status, raw := doListLateFees(t, librarianToken)
	expectStatus(t, http.MethodGet, "/v1/late-fees", status, http.StatusOK, raw)
	list := decodeJSON[listLateFeesBody](t, raw)
	if len(list.Fees) != 0 {
		t.Fatalf("destroyed-key message assessed %d fee(s), want 0: %+v", len(list.Fees), list.Fees)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var count int
	if err := testApp.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM late_fee_ledger WHERE return_ref = $1`, returnRef).Scan(&count); err != nil {
		t.Fatalf("count ledger rows for destroyed-key message: %v", err)
	}
	if count != 0 {
		t.Fatalf("late_fee_ledger has %d row(s) for destroyed-key return_ref, want 0", count)
	}
}

func TestPoisonQueuePreservesCiphertext(t *testing.T) {
	resetDB(t)
	drainPoisonChannel()

	patronID := newUUID()
	eventID := newUUID()
	const plaintextSecret = "poison-plaintext-probe-secret"
	plaintext := []byte(plaintextSecret)
	aad, err := messaging.BuildAAD(eventID, events.LoanReturnedLateV1, traceBC)
	if err != nil {
		t.Fatalf("build AAD: %v", err)
	}
	ciphertext, keyVersion := encryptEntityForTest(
		t,
		persistence.EntityScopePatron,
		patronID,
		plaintext,
		aad,
	)
	meta := map[string]string{}
	if err := (messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        events.LoanReturnedLateV1,
		BC:          traceBC,
		ContentType: messaging.ContentTypeProtobuf,
		EventID:     eventID,
		Encryption:  messaging.EncryptionEntity,
		Enc: messaging.EncryptionHeader{
			Version:    "1",
			Scope:      persistence.EntityScopePatron,
			ScopeID:    patronID,
			KeyVersion: keyVersion,
		},
	}).ApplyToMap(meta); err != nil {
		t.Fatalf("stamp envelope metadata: %v", err)
	}
	publishDirect(t, eventID, ciphertext, meta)

	deadline := time.After(5 * time.Second)
	var poison *message.Message
	for poison == nil {
		select {
		case msg := <-testPoisonCh:
			if msg.UUID == eventID {
				poison = msg
			} else {
				msg.Ack()
			}
		case <-deadline:
			t.Fatalf("timed out waiting for poison message %s", eventID)
		}
	}
	poison.Ack()
	if !bytes.Equal(poison.Payload, ciphertext) {
		t.Fatalf("poison payload differs from ciphertext: got %d bytes, want %d bytes", len(poison.Payload), len(ciphertext))
	}
	if bytes.Equal(poison.Payload, plaintext) || bytes.Contains(poison.Payload, []byte(plaintextSecret)) {
		t.Fatalf("poison queue stored plaintext instead of ciphertext")
	}
	if poison.Metadata[messaging.MetaEncryption] != string(messaging.EncryptionEntity) {
		t.Fatalf("poison %s = %q, want entity", messaging.MetaEncryption, poison.Metadata[messaging.MetaEncryption])
	}
	if poison.Metadata[messaging.MetaEncScope] != persistence.EntityScopePatron ||
		poison.Metadata[messaging.MetaEncScopeID] != patronID {
		t.Fatalf("poison encryption scope metadata = %q/%q", poison.Metadata[messaging.MetaEncScope], poison.Metadata[messaging.MetaEncScopeID])
	}
	if strings.TrimSpace(poison.Metadata[middleware.ReasonForPoisonedKey]) == "" {
		t.Fatalf("poison message missing %s", middleware.ReasonForPoisonedKey)
	}
	if strings.TrimSpace(poison.Metadata[middleware.PoisonedTopicKey]) == "" {
		t.Fatalf("poison message missing %s", middleware.PoisonedTopicKey)
	}
	if strings.Contains(poison.Metadata[middleware.ReasonForPoisonedKey], plaintextSecret) {
		t.Fatalf("poison reason leaked plaintext: %q", poison.Metadata[middleware.ReasonForPoisonedKey])
	}
	for key, value := range poison.Metadata {
		if strings.Contains(value, plaintextSecret) {
			t.Fatalf("poison metadata %q leaked plaintext: %q", key, value)
		}
	}
	status, raw := doListLateFees(t, librarianToken)
	expectStatus(t, http.MethodGet, "/v1/late-fees", status, http.StatusOK, raw)
	list := decodeJSON[listLateFeesBody](t, raw)
	if len(list.Fees) != 0 {
		t.Fatalf("poisoned message assessed %d fee(s), want 0", len(list.Fees))
	}
}

func publishDirect(t *testing.T, uuid string, payload []byte, meta map[string]string) {
	t.Helper()
	msg := message.NewMessage(uuid, payload)
	msg.Metadata = message.Metadata(meta)
	if err := testApp.Broker.Publish(events.LoanReturnedLateV1, msg); err != nil {
		t.Fatalf("publish direct late return message: %v", err)
	}
}

func drainPoisonChannel() {
	for {
		select {
		case msg := <-testPoisonCh:
			msg.Ack()
		default:
			return
		}
	}
}
