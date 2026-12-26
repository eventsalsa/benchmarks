//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"

	ledgerdomain "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgerpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	ledgerproj "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	ledgersub "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/subscribers"
	ledgercmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/gateways"
	transfermsg "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/messaging"
	transferpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transferproj "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
	transferreact "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/reactors"
	transfersub "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/subscribers"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public"
	transfercmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	httpdelivery "github.com/eventsalsa/treasury-ledger/services/backend/internal/delivery/http"
)

// TestChoreoScenarios drives all 7 declared .choreo scenarios through REAL wired production
// adapters (PostgreSQL, command.Bus, WebhookHandler, PaymentProviderClient, NotificationGatewayClient,
// SettlementOutboxReactor emitting v1+v2+notify atomically, Watermill subscribers, and async projections)
// and emits CHOREO_TRACE_OUT.
func TestChoreoScenarios(t *testing.T) {
	outPath := os.Getenv("CHOREO_TRACE_OUT")
	if outPath == "" {
		t.Skip("CHOREO_TRACE_OUT not set")
	}

	app := newTestApp(t)

	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/payouts":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"provider_reference":"prov-choreo-ref"}`))
		case "/notifications":
			w.WriteHeader(http.StatusAccepted)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer stub.Close()

	providerClient := gateways.NewPaymentProviderClient(stub.URL, stub.Client())
	notifClient := gateways.NewNotificationGatewayClient(stub.URL, stub.Client())
	whHandler := httpdelivery.NewWebhookHandler(app.CmdBus, testWebhookSec)
	tStore := transferpersist.NewEventStore()
	lStore := ledgerpersist.NewEventStore()
	auditProj := transferproj.NewTransferAuditLogProjection(app.Crypto.RedactedCodec)
	jeProj := ledgerproj.NewJournalEntriesProjection()
	compProj := ledgerproj.NewComplianceReviewsProjection()
	outboxReactor := transferreact.NewSettlementOutboxReactor(app.Crypto.RedactedCodec, watermill.NopLogger{})
	notifySub := transfersub.NewNotifyCustomerSubscriber(app.CmdBus)
	ledgerV1Sub := ledgersub.NewTransferSettledSubscriber(app.CmdBus)
	ledgerV2Sub := ledgersub.NewTransferSettledV2Subscriber(app.CmdBus)

	rec, err := choreo.NewRecorder()
	if err != nil {
		t.Fatalf("new choreo recorder: %v", err)
	}
	tBC := rec.BoundedContext("transfers")
	lBC := rec.BoundedContext("ledger")
	evMetaV1 := map[string]any{"eventVersion": 1}
	evMetaV2 := map[string]any{"eventVersion": 2}

	runTransferEventProjections := func(t *testing.T, ctx context.Context, evCtx context.Context, transferID string, eventName string, meta map[string]any) context.Context {
		t.Helper()
		var pe store.PersistedEvent
		if err := cqrspostgres.InTx(ctx, app.Pool, func(ctx context.Context, tx pgx.Tx) error {
			st, err := tStore.ReadStream(ctx, tx, transferpersist.StreamTypeTransfer, transferID, nil, nil)
			if err != nil {
				return err
			}
			pe = st.Events[len(st.Events)-1]
			return auditProj.Handle(ctx, tx, pe)
		}); err != nil {
			t.Fatalf("run transfer audit projection for %s: %v", eventName, err)
		}
		outCtx, _ := tBC.RecordStepCtx(evCtx, &choreo.Step{
			Kind:     choreo.KindEvent,
			Name:     eventName,
			Metadata: meta,
			Outcome:  choreo.OutcomeSucceeded,
		})
		trace.RecordProjectionUpdate(outCtx, rec, "transfers", trace.ProjectionStep{
			Name:      "transfer_summaries",
			ReadModel: "transfers.transfer_summaries",
			Delivery:  choreo.DeliveryInline,
		})
		trace.RecordProjectionUpdate(outCtx, rec, "transfers", trace.ProjectionStep{
			Name:      "transfer_audit_log",
			ReadModel: "transfers.transfer_audit_log",
			Delivery:  choreo.DeliveryAsync,
		})
		return outCtx
	}

	runLedgerEventProjections := func(t *testing.T, ctx context.Context, evCtx context.Context, entryID string, eventName string) context.Context {
		t.Helper()
		if err := cqrspostgres.InTx(ctx, app.Pool, func(ctx context.Context, tx pgx.Tx) error {
			st, err := lStore.ReadStream(ctx, tx, ledgerpersist.StreamTypeJournalEntry, entryID, nil, nil)
			if err != nil {
				return err
			}
			for _, pe := range st.Events {
				if err := jeProj.Handle(ctx, tx, pe); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Fatalf("run ledger journal_entries projection for %s: %v", eventName, err)
		}
		outCtx, _ := lBC.RecordStepCtx(evCtx, &choreo.Step{
			Kind:     choreo.KindEvent,
			Name:     eventName,
			Metadata: evMetaV1,
			Outcome:  choreo.OutcomeSucceeded,
		})
		trace.RecordProjectionUpdate(outCtx, rec, "ledger", trace.ProjectionStep{
			Name:      "account_balances",
			ReadModel: "ledger.account_balances",
			Delivery:  choreo.DeliveryInline,
		})
		trace.RecordProjectionUpdate(outCtx, rec, "ledger", trace.ProjectionStep{
			Name:      "journal_entries",
			ReadModel: "ledger.journal_entries",
			Delivery:  choreo.DeliveryAsync,
		})
		return outCtx
	}

	runComplianceProjection := func(t *testing.T, ctx context.Context, evCtx context.Context, entryID string, eventName string) context.Context {
		t.Helper()
		if err := cqrspostgres.InTx(ctx, app.Pool, func(ctx context.Context, tx pgx.Tx) error {
			st, err := lStore.ReadStream(ctx, tx, ledgerpersist.StreamTypeJournalEntry, entryID, nil, nil)
			if err != nil {
				return err
			}
			pe := st.Events[len(st.Events)-1]
			return compProj.Handle(ctx, tx, pe)
		}); err != nil {
			t.Fatalf("run ledger compliance_reviews projection for %s: %v", eventName, err)
		}
		outCtx, _ := lBC.RecordStepCtx(evCtx, &choreo.Step{
			Kind:     choreo.KindEvent,
			Name:     eventName,
			Metadata: evMetaV1,
			Outcome:  choreo.OutcomeSucceeded,
		})
		trace.RecordProjectionUpdate(outCtx, rec, "ledger", trace.ProjectionStep{
			Name:      "compliance_reviews",
			ReadModel: "ledger.compliance_reviews",
			Delivery:  choreo.DeliveryAsync,
		})
		return outCtx
	}

	initiateTransfer := func(t *testing.T, ctx context.Context, transferID, customerID, idemKey string, amountMinor int64) {
		t.Helper()
		initCtx, _ := tBC.RecordStepCtx(ctx, &choreo.Step{
			Kind:    choreo.KindCommand,
			Name:    "InitiateTransfer",
			Actor:   "TreasuryOperator",
			Outcome: choreo.OutcomeSucceeded,
		})
		if err := app.CmdBus.Dispatch(initCtx, transfercmdv1.InitiateTransfer{
			TransferID:               transferID,
			CustomerID:               customerID,
			SourceAccountID:          "acct-src-choreo",
			DestinationAccountID:     "acct-dst-choreo",
			AmountMinor:              amountMinor,
			Currency:                 "USD",
			BeneficiaryName:          "Choreo Beneficiary",
			BeneficiaryAccountNumber: "1234567890",
			BeneficiaryRoutingNumber: "021000021",
			IdempotencyKey:           idemKey,
			InitiatedAt:              time.Now().UTC(),
		}); err != nil {
			t.Fatalf("InitiateTransfer(%s): %v", idemKey, err)
		}
		evCtx := runTransferEventProjections(t, ctx, initCtx, transferID, "TransferInitiated", evMetaV1)

		polCtx, _ := tBC.RecordStepCtx(evCtx, &choreo.Step{
			Kind:    choreo.KindPolicy,
			Name:    "ProviderSubmissionPolicy",
			Outcome: choreo.OutcomeSucceeded,
		})
		var provRef string
		if err := trace.RunExternalCall(polCtx, rec, "transfers", "PaymentProvider", func(c context.Context) error {
			var cerr error
			provRef, cerr = providerClient.SubmitPayout(c, gateways.SubmitPayoutRequest{
				TransferID:           transferID,
				IdempotencyKey:       transferID,
				AmountMinor:          amountMinor,
				Currency:             "USD",
				SourceAccountID:      "acct-src-choreo",
				DestinationAccountID: "acct-dst-choreo",
			})
			return cerr
		}, trace.WithOutboundACL("PaymentProvider Outbound ACL")); err != nil {
			t.Fatalf("SubmitPayout: %v", err)
		}
		subCmdCtx, _ := tBC.RecordStepCtx(polCtx, &choreo.Step{
			Kind:    choreo.KindCommand,
			Name:    "MarkTransferSubmitted",
			Outcome: choreo.OutcomeSucceeded,
		})
		if err := app.CmdBus.Dispatch(subCmdCtx, transfercmdv1.MarkTransferSubmitted{
			TransferID:        transferID,
			ProviderReference: provRef,
			SubmittedAt:       time.Now().UTC(),
		}); err != nil {
			t.Fatalf("MarkTransferSubmitted: %v", err)
		}
		runTransferEventProjections(t, ctx, subCmdCtx, transferID, "TransferSubmitted", evMetaV1)
	}

	settleViaWebhookAndFanOut := func(t *testing.T, ctx context.Context, transferID, customerID string, highValue bool) string {
		t.Helper()
		whBody, _ := json.Marshal(map[string]string{
			"event":               "transfer.settled",
			"transfer_id":         transferID,
			"provider_reference":  "prov-choreo-ref",
			"settlement_rail":     "FEDWIRE",
			"settlement_batch_id": "batch-choreo-1",
			"occurred_at":         time.Now().UTC().Format(time.RFC3339),
		})
		tsH, sigH := signWebhookBody(testWebhookSec, time.Now(), whBody)

		var settledEvCtx context.Context
		if err := trace.RunInboundExternal(ctx, rec, "transfers", "PaymentProvider", func(inCtx context.Context) error {
			cmdCtx, _ := tBC.RecordStepCtx(inCtx, &choreo.Step{
				Kind:     choreo.KindCommand,
				Name:     "RecordProviderSettlement",
				External: "PaymentProvider",
				Outcome:  choreo.OutcomeSucceeded,
			})
			req := httptest.NewRequest(http.MethodPost, "/webhooks/payment-provider", bytes.NewReader(whBody))
			req.Header.Set(httpdelivery.HeaderProviderTimestamp, tsH)
			req.Header.Set(httpdelivery.HeaderProviderSignature, sigH)
			rw := httptest.NewRecorder()
			whHandler.ServeHTTP(rw, req)
			if rw.Code != http.StatusOK {
				t.Fatalf("settlement webhook returned %d: %s", rw.Code, rw.Body.String())
			}
			settledEvCtx = runTransferEventProjections(t, ctx, cmdCtx, transferID, "TransferSettled", evMetaV2)
			return nil
		}, trace.WithInboundACL("PaymentProvider Inbound ACL")); err != nil {
			t.Fatalf("settlement webhook flow: %v", err)
		}

		// Execute REAL SettlementOutboxReactor in PostgreSQL tx and read all 3 outbox messages.
		if err := cqrspostgres.InTx(ctx, app.Pool, func(ctx context.Context, tx pgx.Tx) error {
			st, err := tStore.ReadStream(ctx, tx, transferpersist.StreamTypeTransfer, transferID, nil, nil)
			if err != nil {
				return err
			}
			return outboxReactor.React(ctx, tx, st.Events[len(st.Events)-1])
		}); err != nil {
			t.Fatalf("SettlementOutboxReactor.React: %v", err)
		}

		var notifyMsg, v1Msg, v2Msg *message.Message
		rows, err := app.Pool.Query(ctx, `SELECT payload FROM infrastructure.outbox_messages ORDER BY "offset" DESC LIMIT 3`)
		if err != nil {
			t.Fatalf("read outbox rows: %v", err)
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				t.Fatalf("scan outbox row: %v", err)
			}
			var env struct {
				DestinationTopic string            `json:"destination_topic"`
				Payload          []byte            `json:"payload"`
				Metadata         map[string]string `json:"metadata"`
			}
			if err := json.Unmarshal(raw, &env); err != nil {
				t.Fatalf("unmarshal forwarder envelope: %v", err)
			}
			m := message.NewMessage(uuid.NewV7().String(), env.Payload)
			for k, v := range env.Metadata {
				m.Metadata.Set(k, v)
			}
			switch env.DestinationTopic {
			case public.TopicNotifyCustomerOfSettlementV1:
				notifyMsg = m
			case public.TopicTransferSettledV1:
				v1Msg = m
			case public.TopicTransferSettledV2:
				v2Msg = m
			}
		}
		if notifyMsg == nil || v1Msg == nil || v2Msg == nil {
			t.Fatalf("expected all 3 outbox messages (notify=%v v1=%v v2=%v)", notifyMsg != nil, v1Msg != nil, v2Msg != nil)
		}

		// Customer notification branch via real Watermill subscriber + NotificationGatewayClient.
		notifPolCtx, _ := tBC.RecordStepCtx(settledEvCtx, &choreo.Step{
			Kind:    choreo.KindPolicy,
			Name:    "SettlementNotificationPolicy",
			Outcome: choreo.OutcomeSucceeded,
		})
		notifyCmdCtx, _ := tBC.RecordStepCtx(notifPolCtx, &choreo.Step{
			Kind:    choreo.KindCommand,
			Name:    "NotifyCustomerOfSettlement",
			Outcome: choreo.OutcomeSucceeded,
		})
		if err := notifySub(notifyMsg); err != nil {
			t.Fatalf("notifySub: %v", err)
		}
		notifyEvCtx := runTransferEventProjections(t, ctx, notifyCmdCtx, transferID, "TransferNotificationDispatched", evMetaV1)
		delivPolCtx, _ := tBC.RecordStepCtx(notifyEvCtx, &choreo.Step{
			Kind:    choreo.KindPolicy,
			Name:    "NotificationDeliveryPolicy",
			Outcome: choreo.OutcomeSucceeded,
		})
		if err := trace.RunExternalCall(delivPolCtx, rec, "transfers", "NotificationGateway", func(c context.Context) error {
			return notifClient.SendNotification(c, gateways.NotificationRequest{
				TransferID: transferID,
				CustomerID: customerID,
				Kind:       "transfer_settled",
			})
		}, trace.WithOutboundACL("Notification Outbound ACL")); err != nil {
			t.Fatalf("SendNotification: %v", err)
		}

		// Execute REAL ledger v1 AND v2 subscribers against the outbox messages.
		if err := ledgerV1Sub(v1Msg); err != nil {
			t.Fatalf("ledgerV1Sub: %v", err)
		}
		if err := ledgerV2Sub(v2Msg); err != nil {
			t.Fatalf("ledgerV2Sub: %v", err)
		}
		entryID := ledgerdomain.EntryIDForTransfer(uuid.MustParse(transferID)).String()

		// V1 integration contract branch.
		outACL1, _ := tBC.RecordStepCtx(settledEvCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			Name:         "TransferSettled Outbound ACL",
			Contract:     public.TopicTransferSettledV1,
			BoundaryRole: choreo.BoundaryOutboundACL,
			Outcome:      choreo.OutcomeSucceeded,
		})
		contract1Ctx, _ := tBC.RecordStepCtx(outACL1, &choreo.Step{
			Kind:         choreo.KindBoundary,
			Name:         "TransferSettled v1",
			Contract:     public.TopicTransferSettledV1,
			BoundaryRole: choreo.BoundaryIntegrationEvent,
			Outcome:      choreo.OutcomeSucceeded,
		})
		inACL1, _ := lBC.RecordStepCtx(contract1Ctx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			Name:         "TransferSettled Inbound ACL",
			Contract:     public.TopicTransferSettledV1,
			BoundaryRole: choreo.BoundaryInboundACL,
			Outcome:      choreo.OutcomeSucceeded,
		})
		ledgerPol1Ctx, _ := lBC.RecordStepCtx(inACL1, &choreo.Step{
			Kind:    choreo.KindPolicy,
			Name:    "TransferSettledPolicy",
			Outcome: choreo.OutcomeSucceeded,
		})
		postCmd1Ctx, _ := lBC.RecordStepCtx(ledgerPol1Ctx, &choreo.Step{
			Kind:    choreo.KindCommand,
			Name:    "PostSettlementEntry",
			Outcome: choreo.OutcomeSucceeded,
		})
		runLedgerEventProjections(t, ctx, postCmd1Ctx, entryID, "JournalEntryPosted")

		// V2 integration contract branch.
		outACL2, _ := tBC.RecordStepCtx(settledEvCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			Name:         "TransferSettled V2 Outbound ACL",
			Contract:     public.TopicTransferSettledV2,
			BoundaryRole: choreo.BoundaryOutboundACL,
			Outcome:      choreo.OutcomeSucceeded,
		})
		contract2Ctx, _ := tBC.RecordStepCtx(outACL2, &choreo.Step{
			Kind:         choreo.KindBoundary,
			Name:         "TransferSettled v2",
			Contract:     public.TopicTransferSettledV2,
			BoundaryRole: choreo.BoundaryIntegrationEvent,
			Outcome:      choreo.OutcomeSucceeded,
		})
		inACL2, _ := lBC.RecordStepCtx(contract2Ctx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			Name:         "TransferSettled V2 Inbound ACL",
			Contract:     public.TopicTransferSettledV2,
			BoundaryRole: choreo.BoundaryInboundACL,
			Outcome:      choreo.OutcomeSucceeded,
		})
		ledgerPol2Ctx, _ := lBC.RecordStepCtx(inACL2, &choreo.Step{
			Kind:    choreo.KindPolicy,
			Name:    "TransferSettledPolicy",
			Outcome: choreo.OutcomeSucceeded,
		})
		postCmd2Ctx, _ := lBC.RecordStepCtx(ledgerPol2Ctx, &choreo.Step{
			Kind:    choreo.KindCommand,
			Name:    "PostSettlementEntry",
			Outcome: choreo.OutcomeSucceeded,
		})
		runLedgerEventProjections(t, ctx, postCmd2Ctx, entryID, "JournalEntryPosted")

		if highValue {
			inACL2HV, _ := lBC.RecordStepCtx(contract2Ctx, &choreo.Step{
				Kind:         choreo.KindBoundary,
				Name:         "TransferSettled V2 Inbound ACL",
				Contract:     public.TopicTransferSettledV2,
				BoundaryRole: choreo.BoundaryInboundACL,
				Outcome:      choreo.OutcomeSucceeded,
			})
			ledgerPol2HV, _ := lBC.RecordStepCtx(inACL2HV, &choreo.Step{
				Kind:    choreo.KindPolicy,
				Name:    "TransferSettledPolicy",
				Outcome: choreo.OutcomeSucceeded,
			})
			compCmdCtx, _ := lBC.RecordStepCtx(ledgerPol2HV, &choreo.Step{
				Kind:    choreo.KindCommand,
				Name:    "RequestComplianceReview",
				Outcome: choreo.OutcomeSucceeded,
			})
			runComplianceProjection(t, ctx, compCmdCtx, entryID, "ComplianceReviewRequested")
		}
		return entryID
	}

	_ = transfermsg.OutboxMessagesTable

	// 1. happy-transfer-settlement (standard value: no compliance review)
	ctx1 := choreo.WithFlowKey(context.Background(), "happy-transfer-settlement")
	t1, c1 := uuid.NewV7().String(), uuid.NewV7().String()
	initiateTransfer(t, ctx1, t1, c1, "choreo-idem-1", 10000)
	settleViaWebhookAndFanOut(t, ctx1, t1, c1, false)

	// 2. high-value-transfer-settlement-compliance-review (high value >= 1_000_000)
	ctxHV := choreo.WithFlowKey(context.Background(), "high-value-transfer-settlement-compliance-review")
	tHV, cHV := uuid.NewV7().String(), uuid.NewV7().String()
	initiateTransfer(t, ctxHV, tHV, cHV, "choreo-idem-hv", 1_500_000)
	entryHV := settleViaWebhookAndFanOut(t, ctxHV, tHV, cHV, true)
	compDoneCmdCtx, _ := lBC.RecordStepCtx(ctxHV, &choreo.Step{
		Kind:    choreo.KindCommand,
		Name:    "CompleteComplianceReview",
		Actor:   "ComplianceOfficer",
		Outcome: choreo.OutcomeSucceeded,
	})
	if err := app.CmdBus.Dispatch(compDoneCmdCtx, ledgercmdv1.CompleteComplianceReview{
		EntryID:     entryHV,
		Decision:    "approved",
		Notes:       "verified",
		CompletedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("CompleteComplianceReview: %v", err)
	}
	runComplianceProjection(t, ctxHV, compDoneCmdCtx, entryHV, "ComplianceReviewCompleted")

	// 3. transfer-settlement-failed
	ctx2 := choreo.WithFlowKey(context.Background(), "transfer-settlement-failed")
	t2, c2 := uuid.NewV7().String(), uuid.NewV7().String()
	initiateTransfer(t, ctx2, t2, c2, "choreo-idem-2", 10000)
	failBody, _ := json.Marshal(map[string]string{
		"event":       "transfer.failed",
		"transfer_id": t2,
		"reason":      "insufficient funds",
		"occurred_at": time.Now().UTC().Format(time.RFC3339),
	})
	ftsH, fsigH := signWebhookBody(testWebhookSec, time.Now(), failBody)
	if err := trace.RunInboundExternal(ctx2, rec, "transfers", "PaymentProvider", func(inCtx context.Context) error {
		cmdCtx, _ := tBC.RecordStepCtx(inCtx, &choreo.Step{
			Kind:     choreo.KindCommand,
			Name:     "RecordProviderFailure",
			External: "PaymentProvider",
			Outcome:  choreo.OutcomeSucceeded,
		})
		req := httptest.NewRequest(http.MethodPost, "/webhooks/payment-provider", bytes.NewReader(failBody))
		req.Header.Set(httpdelivery.HeaderProviderTimestamp, ftsH)
		req.Header.Set(httpdelivery.HeaderProviderSignature, fsigH)
		rw := httptest.NewRecorder()
		whHandler.ServeHTTP(rw, req)
		if rw.Code != http.StatusOK {
			t.Fatalf("failure webhook returned %d: %s", rw.Code, rw.Body.String())
		}
		failEvCtx := runTransferEventProjections(t, ctx2, cmdCtx, t2, "TransferFailed", evMetaV1)
		failPolCtx, _ := tBC.RecordStepCtx(failEvCtx, &choreo.Step{
			Kind:    choreo.KindPolicy,
			Name:    "FailureNotificationPolicy",
			Outcome: choreo.OutcomeSucceeded,
		})
		return trace.RunExternalCall(failPolCtx, rec, "transfers", "NotificationGateway", func(c context.Context) error {
			return notifClient.SendNotification(c, gateways.NotificationRequest{
				TransferID: t2,
				CustomerID: c2,
				Kind:       "transfer_failed",
				Reason:     "insufficient funds",
			})
		}, trace.WithOutboundACL("Notification Outbound ACL"))
	}, trace.WithInboundACL("PaymentProvider Inbound ACL")); err != nil {
		t.Fatalf("failure flow: %v", err)
	}

	// 4. transfer-invalid-initiation-rejected
	ctx3 := choreo.WithFlowKey(context.Background(), "transfer-invalid-initiation-rejected")
	if err := app.CmdBus.Dispatch(ctx3, transfercmdv1.InitiateTransfer{
		TransferID:  uuid.NewV7().String(),
		CustomerID:  uuid.NewV7().String(),
		AmountMinor: -10,
		Currency:    "USD",
	}); err == nil {
		t.Fatalf("expected invalid InitiateTransfer to be rejected")
	}
	tBC.RecordStep(ctx3, &choreo.Step{
		Kind:    choreo.KindCommand,
		Name:    "InitiateTransfer",
		Actor:   "TreasuryOperator",
		Outcome: choreo.OutcomeRejected,
	})

	// 5. transfer-cancelled-by-operator (while still Initiated, delayed submission rejected)
	ctx4 := choreo.WithFlowKey(context.Background(), "transfer-cancelled-by-operator")
	t4, c4 := uuid.NewV7().String(), uuid.NewV7().String()
	initCtx4, _ := tBC.RecordStepCtx(ctx4, &choreo.Step{
		Kind:    choreo.KindCommand,
		Name:    "InitiateTransfer",
		Actor:   "TreasuryOperator",
		Outcome: choreo.OutcomeSucceeded,
	})
	if err := app.CmdBus.Dispatch(initCtx4, transfercmdv1.InitiateTransfer{
		TransferID:               t4,
		CustomerID:               c4,
		SourceAccountID:          "acct-src-choreo",
		DestinationAccountID:     "acct-dst-choreo",
		AmountMinor:              5000,
		Currency:                 "EUR",
		BeneficiaryName:          "Cancel Beneficiary",
		BeneficiaryAccountNumber: "999900001111",
		BeneficiaryRoutingNumber: "021000021",
		IdempotencyKey:           "choreo-idem-4",
		InitiatedAt:              time.Now().UTC(),
	}); err != nil {
		t.Fatalf("InitiateTransfer(cancel): %v", err)
	}
	initEv4 := runTransferEventProjections(t, ctx4, initCtx4, t4, "TransferInitiated", evMetaV1)
	polCtx4, _ := tBC.RecordStepCtx(initEv4, &choreo.Step{
		Kind:    choreo.KindPolicy,
		Name:    "ProviderSubmissionPolicy",
		Outcome: choreo.OutcomeSucceeded,
	})
	if err := trace.RunExternalCall(polCtx4, rec, "transfers", "PaymentProvider", func(c context.Context) error {
		_, cerr := providerClient.SubmitPayout(c, gateways.SubmitPayoutRequest{
			TransferID:           t4,
			IdempotencyKey:       t4,
			AmountMinor:          5000,
			Currency:             "EUR",
			SourceAccountID:      "acct-src-choreo",
			DestinationAccountID: "acct-dst-choreo",
		})
		return cerr
	}, trace.WithOutboundACL("PaymentProvider Outbound ACL")); err != nil {
		t.Fatalf("SubmitPayout(cancel): %v", err)
	}
	cancelCmdCtx, _ := tBC.RecordStepCtx(ctx4, &choreo.Step{
		Kind:    choreo.KindCommand,
		Name:    "CancelTransfer",
		Actor:   "TreasuryOperator",
		Outcome: choreo.OutcomeSucceeded,
	})
	if err := app.CmdBus.Dispatch(cancelCmdCtx, transfercmdv1.CancelTransfer{
		TransferID:  t4,
		Reason:      "operator aborted before submission",
		CancelledAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("CancelTransfer: %v", err)
	}
	runTransferEventProjections(t, ctx4, cancelCmdCtx, t4, "TransferCancelled", evMetaV1)
	if err := app.CmdBus.Dispatch(polCtx4, transfercmdv1.MarkTransferSubmitted{
		TransferID:        t4,
		ProviderReference: "prov-late-cancel",
		SubmittedAt:       time.Now().UTC(),
	}); err == nil {
		t.Fatalf("expected MarkTransferSubmitted after CancelTransfer to be rejected")
	}
	tBC.RecordStep(polCtx4, &choreo.Step{
		Kind:    choreo.KindCommand,
		Name:    "MarkTransferSubmitted",
		Outcome: choreo.OutcomeRejected,
	})

	// 6. transfer-banking-details-erased
	ctx5 := choreo.WithFlowKey(context.Background(), "transfer-banking-details-erased")
	t5, c5 := uuid.NewV7().String(), uuid.NewV7().String()
	initiateTransfer(t, ctx5, t5, c5, "choreo-idem-5", 10000)
	settleViaWebhookAndFanOut(t, ctx5, t5, c5, false)
	eraseCmdCtx, _ := tBC.RecordStepCtx(ctx5, &choreo.Step{
		Kind:    choreo.KindCommand,
		Name:    "EraseTransferBankingDetails",
		Actor:   "TreasuryOperator",
		Outcome: choreo.OutcomeSucceeded,
	})
	if err := app.CmdBus.Dispatch(eraseCmdCtx, transfercmdv1.EraseTransferBankingDetails{
		TransferID: t5,
		ErasedAt:   time.Now().UTC(),
	}); err != nil {
		t.Fatalf("EraseTransferBankingDetails: %v", err)
	}
	runTransferEventProjections(t, ctx5, eraseCmdCtx, t5, "TransferBankingDetailsErased", evMetaV1)

	// 7. journal-entry-reversed
	ctx6 := choreo.WithFlowKey(context.Background(), "journal-entry-reversed")
	t6, c6 := uuid.NewV7().String(), uuid.NewV7().String()
	initiateTransfer(t, ctx6, t6, c6, "choreo-idem-6", 10000)
	entryID6 := settleViaWebhookAndFanOut(t, ctx6, t6, c6, false)
	revCmdCtx, _ := lBC.RecordStepCtx(ctx6, &choreo.Step{
		Kind:    choreo.KindCommand,
		Name:    "ReverseJournalEntry",
		Actor:   "FinanceController",
		Outcome: choreo.OutcomeSucceeded,
	})
	if err := app.CmdBus.Dispatch(revCmdCtx, ledgercmdv1.ReverseJournalEntry{
		EntryID:    entryID6,
		Reason:     "choreo reversal",
		ReversedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("ReverseJournalEntry: %v", err)
	}
	runLedgerEventProjections(t, ctx6, revCmdCtx, entryID6, "JournalEntryReversed")

	if err := rec.WriteSnapshot(outPath); err != nil {
		t.Fatalf("write choreo snapshot: %v", err)
	}
}
