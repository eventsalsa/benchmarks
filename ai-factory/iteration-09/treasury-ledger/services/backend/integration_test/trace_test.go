//go:build integration

package integration_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"example.com/treasury-ledger/internal/bootstrap"
	compliancepublic "example.com/treasury-ledger/internal/component/compliance/public"
	compliancecommands "example.com/treasury-ledger/internal/component/compliance/public/commands/v1"
	ledgercommands "example.com/treasury-ledger/internal/component/ledger/public/commands/v1"
	transfermessaging "example.com/treasury-ledger/internal/component/transfers/infra/messaging"
	transferspublic "example.com/treasury-ledger/internal/component/transfers/public"
	transferscommands "example.com/treasury-ledger/internal/component/transfers/public/commands/v1"
	contractsv1 "example.com/treasury-ledger/internal/component/transfers/public/events/v1"
	contractsv2 "example.com/treasury-ledger/internal/component/transfers/public/events/v2"
	"example.com/treasury-ledger/internal/delivery/httpapi"
)

const (
	traceStandaloneMetadata  = "choreo-standalone"
	traceFlowKeyMetadata     = "choreo-flow-key"
	settlementContractName   = "transfers.integration.transfer_settled.v1"
	settlementContractNameV2 = "transfers.integration.transfer_settled.v2"
)

type traceExternalKey struct{}

func traceExternalFromContext(ctx context.Context) string {
	value, _ := ctx.Value(traceExternalKey{}).(string)
	return value
}

func traceActorFromContext(ctx context.Context) string {
	principal, ok := httpapi.PrincipalFromContext(ctx)
	if !ok {
		return ""
	}
	switch principal.Role {
	case httpapi.RoleCustomer:
		return "Customer"
	case httpapi.RoleComplianceReviewer:
		return "ComplianceReviewer"
	default:
		return ""
	}
}

func traceResolveBC(cmd any) string {
	switch cmd.(type) {
	case transferscommands.CreateTransfer, transferscommands.RecordPaymentProviderWebhook:
		return "transfers"
	case ledgercommands.PostSettlement:
		return "ledger"
	case compliancecommands.RequestComplianceReview, compliancecommands.RecordComplianceDecision:
		return "compliance"
	default:
		return ""
	}
}

func traceRejectionClassifier(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, transferspublic.ErrInvalidAmount) ||
		errors.Is(err, transferspublic.ErrInvalidCurrency) ||
		errors.Is(err, transferspublic.ErrInvalidAccountDetails) ||
		errors.Is(err, transferspublic.ErrTransferNotFound) ||
		errors.Is(err, transferspublic.ErrProviderReferenceMissing) ||
		errors.Is(err, transferspublic.ErrFailureCodeMissing) ||
		errors.Is(err, transferspublic.ErrTransferAlreadyExists) ||
		errors.Is(err, transferspublic.ErrInvalidProviderStatus) ||
		errors.Is(err, compliancepublic.ErrInvalidTransferID) ||
		errors.Is(err, compliancepublic.ErrInvalidDecision) ||
		errors.Is(err, compliancepublic.ErrReasonMissing) ||
		errors.Is(err, compliancepublic.ErrReasonTooLong) ||
		errors.Is(err, compliancepublic.ErrReviewNotFound) ||
		errors.Is(err, compliancepublic.ErrReviewConflict)
}

func newTraceHooks(rec *choreo.Recorder) (bootstrap.Hooks, []func(http.Handler) http.Handler) {
	hooks := bootstrap.Hooks{
		TransferEventStore: func(inner store.EventStore) store.EventStore {
			return trace.WrapEventStore(rec, "transfers", inner)
		},
		LedgerEventStore: func(inner store.EventStore) store.EventStore {
			return trace.WrapEventStore(rec, "ledger", inner)
		},
		ComplianceEventStore: func(inner store.EventStore) store.EventStore {
			return trace.WrapEventStore(rec, "compliance", inner)
		},
		TransferProjection: func(inner cqrspostgres.Projection) cqrspostgres.Projection {
			return trace.WrapInlineProjection(rec, "transfers", "transfer_summaries", inner,
				trace.WithProjectionName("transfer_summaries"),
				trace.WithOperation("upsert"),
			)
		},
		LedgerPostingsProjection: func(inner cqrspostgres.Projection) cqrspostgres.Projection {
			return trace.WrapInlineProjection(rec, "ledger", "ledger_postings", inner,
				trace.WithProjectionName("ledger_postings"),
				trace.WithOperation("upsert"),
			)
		},
		LedgerBalancesProjection: func(inner cqrspostgres.Projection) cqrspostgres.Projection {
			return trace.WrapInlineProjection(rec, "ledger", "account_balances", inner,
				trace.WithProjectionName("account_balances"),
				trace.WithOperation("upsert"),
			)
		},
		ComplianceProjection: func(inner cqrspostgres.Projection) cqrspostgres.Projection {
			return trace.WrapInlineProjection(rec, "compliance", "compliance_reviews", inner,
				trace.WithProjectionName("compliance_reviews"),
				trace.WithOperation("upsert"),
			)
		},
		CommandMiddlewares: []command.Middleware{
			trace.RoutedCommandMiddleware(rec, traceResolveBC,
				trace.WithActorExtractor(traceActorFromContext),
				trace.WithExternalExtractor(traceExternalFromContext),
				trace.WithRejectionClassifier(traceRejectionClassifier),
			),
		},
		PaymentProviderHTTPClient: func(client *http.Client) *http.Client {
			return trace.WrapHTTPClient(rec, "transfers", "PaymentProvider", client,
				trace.WithOutboundACL("PaymentProvider Submission ACL"),
			)
		},
		CustomerNotifierHTTPClient: func(client *http.Client) *http.Client {
			return trace.WrapHTTPClient(rec, "transfers", "CustomerNotifier", client,
				trace.WithOutboundACL("CustomerNotifier Outbound ACL"),
			)
		},
		ProviderSubmissionReactor: func(inner consumer.Reactor) consumer.Reactor {
			return trace.WrapReactor(rec, "transfers", inner, trace.WithPolicyName("PaymentSubmissionPolicy"))
		},
		SettlementFanoutReactor: func(inner consumer.TxReactor) consumer.TxReactor {
			return trace.WrapTxReactor(rec, "transfers", inner, trace.WithPolicyName("SettlementNotificationPolicy"))
		},
		NotificationContextHook: func(ctx context.Context, msg *message.Message) context.Context {
			return trace.ForMessageMetadata(ctx, rec, msg.Metadata,
				trace.WithPolicy("transfers", "SettlementNotificationPolicy"),
			)
		},
		LedgerContextHook: func(ctx context.Context, msg *message.Message) context.Context {
			return traceLedgerContext(rec, ctx, msg)
		},
		ComplianceContextHook: func(ctx context.Context, msg *message.Message) context.Context {
			return traceComplianceContext(rec, ctx, msg)
		},
	}
	httpMiddlewares := []func(http.Handler) http.Handler{
		func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ctx := r.Context()
				if flowKey := r.Header.Get(flowHeader); flowKey != "" {
					ctx = choreo.WithFlowKey(ctx, flowKey)
				}
				if r.URL.Path == "/v1/webhooks/payment-provider" {
					ctx = context.WithValue(ctx, traceExternalKey{}, "PaymentProvider")
				}
				next.ServeHTTP(w, r.WithContext(ctx))
			})
		},
		trace.ExternalWebhookMiddleware(rec, "transfers", "PaymentProvider",
			trace.WithInboundACL("PaymentProvider Webhook ACL"),
			trace.WithWebhookMatcher(func(r *http.Request) bool {
				return r.URL.Path == "/v1/webhooks/payment-provider"
			}),
		),
	}
	return hooks, httpMiddlewares
}

func traceLedgerContext(rec *choreo.Recorder, ctx context.Context, msg *message.Message) context.Context {
	if external := msg.Metadata[traceStandaloneMetadata]; external != "" {
		flowKey := msg.Metadata[traceFlowKeyMetadata]
		if flowKey != "" {
			ctx = choreo.WithFlowKey(ctx, flowKey)
		}
		var inboundCtx context.Context
		if err := trace.RunExternalWebhook(ctx, rec, "ledger", external, func(c context.Context) error {
			inboundCtx = c
			return nil
		},
			trace.WithInboundACL("TransferSettled Inbound ACL"),
			trace.WithExternalMapping(external+" -> ledger.PostSettlement"),
		); err != nil {
			return ctx
		}
		if inboundCtx == nil {
			return ctx
		}
		return context.WithValue(inboundCtx, traceExternalKey{}, external)
	}

	parentCtx := trace.ForMessageMetadata(ctx, rec, msg.Metadata)
	if _, ok := choreo.TraceStateFromContext(parentCtx); !ok {
		return parentCtx
	}
	outboundCtx, _ := rec.BoundedContext("transfers").RecordStepCtx(parentCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		Name:         "TransferSettled Outbound ACL",
		BoundaryRole: choreo.BoundaryOutboundACL,
		Contract:     settlementContractName,
		Mapping:      "domain.TransferSettled -> " + settlementContractName,
		Outcome:      choreo.OutcomeSucceeded,
	})
	integrationCtx, _ := rec.BoundedContext("transfers").RecordStepCtx(outboundCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		Name:         "TransferSettled v1",
		BoundaryRole: choreo.BoundaryIntegrationEvent,
		Contract:     settlementContractName,
		Mapping:      "Published integration contract",
		Outcome:      choreo.OutcomeSucceeded,
	})
	inboundCtx, _ := rec.BoundedContext("ledger").RecordStepCtx(integrationCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		Name:         "TransferSettled Inbound ACL",
		BoundaryRole: choreo.BoundaryInboundACL,
		Contract:     settlementContractName,
		Outcome:      choreo.OutcomeSucceeded,
	})
	policyCtx, _ := rec.BoundedContext("ledger").RecordStepCtx(inboundCtx, &choreo.Step{
		Kind:    choreo.KindPolicy,
		Name:    "TransferSettledInboundPolicy",
		Outcome: choreo.OutcomeSucceeded,
	})
	return policyCtx
}

func traceComplianceContext(rec *choreo.Recorder, ctx context.Context, msg *message.Message) context.Context {
	if external := msg.Metadata[traceStandaloneMetadata]; external != "" {
		flowKey := msg.Metadata[traceFlowKeyMetadata]
		if flowKey != "" {
			ctx = choreo.WithFlowKey(ctx, flowKey)
		}
		var inboundCtx context.Context
		if err := trace.RunExternalWebhook(ctx, rec, "compliance", external, func(c context.Context) error {
			inboundCtx = c
			return nil
		},
			trace.WithInboundACL("Settlement V2 Inbound ACL"),
			trace.WithExternalMapping(external+" -> compliance.RequestComplianceReview"),
		); err != nil {
			return ctx
		}
		if inboundCtx == nil {
			return ctx
		}
		return context.WithValue(inboundCtx, traceExternalKey{}, external)
	}

	parentCtx := trace.ForMessageMetadata(ctx, rec, msg.Metadata)
	if _, ok := choreo.TraceStateFromContext(parentCtx); !ok {
		return parentCtx
	}
	outboundCtx, _ := rec.BoundedContext("transfers").RecordStepCtx(parentCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		Name:         "TransferSettled V2 Outbound ACL",
		BoundaryRole: choreo.BoundaryOutboundACL,
		Contract:     settlementContractNameV2,
		Mapping:      "domain.TransferSettled -> " + settlementContractNameV2,
		Outcome:      choreo.OutcomeSucceeded,
	})
	integrationCtx, _ := rec.BoundedContext("transfers").RecordStepCtx(outboundCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		Name:         "TransferSettled v2",
		BoundaryRole: choreo.BoundaryIntegrationEvent,
		Contract:     settlementContractNameV2,
		Mapping:      "Published integration contract",
		Outcome:      choreo.OutcomeSucceeded,
	})
	inboundCtx, _ := rec.BoundedContext("compliance").RecordStepCtx(integrationCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		Name:         "Settlement V2 Inbound ACL",
		BoundaryRole: choreo.BoundaryInboundACL,
		Contract:     settlementContractNameV2,
		Outcome:      choreo.OutcomeSucceeded,
	})
	policyCtx, _ := rec.BoundedContext("compliance").RecordStepCtx(inboundCtx, &choreo.Step{
		Kind:    choreo.KindPolicy,
		Name:    "HighValueSettlementPolicy",
		Outcome: choreo.OutcomeSucceeded,
	})
	return policyCtx
}

func TestChoreographyTrace(t *testing.T) {
	outputPath := os.Getenv("CHOREO_TRACE_OUT")
	rawDir := os.Getenv(choreo.EnvRawDir)
	if outputPath == "" && rawDir == "" {
		t.Skip("CHOREO_TRACE_OUT or CHOREO_RAW_DIR not set")
	}
	if outputPath == "" {
		outputPath = "/tmp/choreography-trace.json"
	}

	rec := choreo.NewRecorder()
	hooks, httpMiddlewares := newTraceHooks(rec)
	env := startTestEnvWithHTTP(t, func(h *bootstrap.Hooks, _ *bootstrap.Config) {
		*h = hooks
	}, httpMiddlewares...)

	// create-transfer
	env.flowKey = "create-transfer"
	status, _, body := env.createTransfer(customerAToken, 11000)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	waitFor(t, 10*time.Second, "provider submission", func() bool {
		return len(env.provider.submissionsSnapshot()) == 1
	})

	// create-transfer-rejected
	env.flowKey = "create-transfer-rejected"
	invalidReq := map[string]any{
		"amount_minor": 1000,
		"currency":     "USD",
		"source_account": map[string]any{
			"account_holder": "   ",
			"account_number": "000123456789",
			"bank_code":      "021000021",
		},
		"destination_account": map[string]any{
			"account_holder": "Bob Example",
			"account_number": "987654321000",
			"bank_code":      "021000021",
		},
	}
	if code, _, invalidBody := env.createTransferRaw(invalidReq); code != http.StatusUnprocessableEntity {
		t.Fatalf("rejected create status = %d body=%s", code, invalidBody)
	}

	// provider-webhook-processing
	env.flowKey = "setup"
	status, processingTransfer, body := env.createTransfer(customerAToken, 12000)
	if status != http.StatusCreated {
		t.Fatalf("create processing transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	env.flowKey = "provider-webhook-processing"
	status, body = env.postWebhook(processingTransfer.TransferID, "evt-processing", "transfer.processing", "prov-ref-processing", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("processing webhook status = %d body=%s", status, body)
	}
	waitFor(t, 10*time.Second, "processing projection", func() bool {
		code, summary, _ := env.getTransfer(customerAToken, processingTransfer.TransferID)
		return code == http.StatusOK && summary.Status == "processing"
	})

	// provider-webhook-failed
	env.flowKey = "setup"
	status, failedTransfer, body := env.createTransfer(customerAToken, 13000)
	if status != http.StatusCreated {
		t.Fatalf("create failed transfer status = %d body=%s", status, body)
	}
	env.flowKey = "provider-webhook-failed"
	status, body = env.postWebhook(failedTransfer.TransferID, "evt-failed", "transfer.failed", "prov-ref-failed", "AC01", occurredAt.Add(time.Minute), validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("failed webhook status = %d body=%s", status, body)
	}
	waitFor(t, 10*time.Second, "failed projection", func() bool {
		code, summary, _ := env.getTransfer(customerAToken, failedTransfer.TransferID)
		return code == http.StatusOK && summary.Status == "failed"
	})

	// provider-webhook-noop
	env.flowKey = "setup"
	status, noopTransfer, body := env.createTransfer(customerAToken, 14000)
	if status != http.StatusCreated {
		t.Fatalf("create noop transfer status = %d body=%s", status, body)
	}
	status, body = env.postWebhook(noopTransfer.TransferID, "evt-noop-processing", "transfer.processing", "prov-ref-noop", "", occurredAt.Add(2*time.Minute), validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("setup processing webhook status = %d body=%s", status, body)
	}
	waitFor(t, 10*time.Second, "noop setup processing", func() bool {
		code, summary, _ := env.getTransfer(customerAToken, noopTransfer.TransferID)
		return code == http.StatusOK && summary.Status == "processing"
	})
	env.flowKey = "provider-webhook-noop"
	status, body = env.postWebhook(noopTransfer.TransferID, "evt-noop-processing-dup", "transfer.processing", "prov-ref-noop", "", occurredAt.Add(3*time.Minute), validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("noop webhook status = %d body=%s", status, body)
	}

	// settlement-fanout
	env.flowKey = "setup"
	status, fanoutTransfer, body := env.createTransfer(customerAToken, 1_000_000)
	if status != http.StatusCreated {
		t.Fatalf("create fanout transfer status = %d body=%s", status, body)
	}
	env.flowKey = "settlement-fanout"
	status, body = env.postWebhook(fanoutTransfer.TransferID, "evt-settled", "transfer.settled", "prov-ref-fanout", "", occurredAt.Add(4*time.Minute), validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("fanout settled webhook status = %d body=%s", status, body)
	}
	waitSettled(t, env, fanoutTransfer.TransferID, 1)

	// settlement-journey: one contract-chain flow plus standalone inbound ledger and compliance flows.
	env.flowKey = "setup"
	status, journeyTransfer, body := env.createTransfer(customerAToken, 1_200_000)
	if status != http.StatusCreated {
		t.Fatalf("create journey transfer status = %d body=%s", status, body)
	}
	status, journeyLedgerTransfer, body := env.createTransfer(customerAToken, 16500)
	if status != http.StatusCreated {
		t.Fatalf("create journey ledger transfer status = %d body=%s", status, body)
	}
	env.flowKey = "settlement-journey"
	status, body = env.postWebhook(journeyTransfer.TransferID, "evt-settled", "transfer.settled", "prov-ref-journey", "", occurredAt.Add(5*time.Minute), validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("journey settled webhook status = %d body=%s", status, body)
	}
	waitSettled(t, env, journeyTransfer.TransferID, 2)
	publishStandaloneContract(t, env, journeyLedgerTransfer.TransferID, 16500, "settlement-journey", occurredAt.Add(5*time.Minute))
	waitFor(t, 10*time.Second, "journey standalone ledger posting", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, journeyLedgerTransfer.TransferID)
		return code == http.StatusOK
	})
	journeyComplianceTransferID := uuid.NewString()
	publishTraceStandaloneV2Contract(t, env, journeyComplianceTransferID, 1_000_000, "settlement-journey", occurredAt.Add(5*time.Minute))
	waitFor(t, 10*time.Second, "journey standalone compliance request", func() bool {
		code, _, _ := env.getComplianceReview(complianceReaderToken, journeyComplianceTransferID)
		return code == http.StatusOK
	})

	for _, complianceFlow := range []struct {
		flowKey  string
		decision string
		reason   string
	}{
		{flowKey: "high-value-settlement-compliance-review", decision: "approved", reason: "source of funds verified"},
		{flowKey: "high-value-settlement-compliance-rejected", decision: "rejected", reason: "sanctions match"},
	} {
		transferID := uuid.NewString()
		publishTraceStandaloneV2Contract(t, env, transferID, 1_000_000, complianceFlow.flowKey, occurredAt.Add(5*time.Minute))
		waitFor(t, 10*time.Second, "standalone compliance review "+complianceFlow.flowKey, func() bool {
			code, _, _ := env.getComplianceReview(complianceReaderToken, transferID)
			return code == http.StatusOK
		})
		env.flowKey = complianceFlow.flowKey
		code, _, decisionBody := env.recordComplianceDecision(complianceReviewerToken, transferID, complianceFlow.decision, complianceFlow.reason)
		if code != http.StatusOK {
			t.Fatalf("compliance decision %s status = %d body=%s", complianceFlow.flowKey, code, decisionBody)
		}
	}

	// settlement-posting through the standalone inbound ledger ACL.
	env.flowKey = "setup"
	status, postingTransfer, body := env.createTransfer(customerAToken, 17000)
	if status != http.StatusCreated {
		t.Fatalf("create posting transfer status = %d body=%s", status, body)
	}
	publishStandaloneContract(t, env, postingTransfer.TransferID, 17000, "settlement-posting", occurredAt.Add(6*time.Minute))
	waitFor(t, 10*time.Second, "posting standalone ledger posting", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, postingTransfer.TransferID)
		return code == http.StatusOK
	})

	// settlement-posting-duplicate-noop redelivers an already posted contract.
	publishStandaloneContract(t, env, postingTransfer.TransferID, 17000, "settlement-posting-duplicate-noop", occurredAt.Add(6*time.Minute))
	waitFor(t, 10*time.Second, "duplicate contract consumed", func() bool {
		var offset int64
		if err := env.pool.QueryRow(env.ctx, `
			SELECT COALESCE(MAX(offset_acked), 0) FROM messaging.offsets_transfers_integration_transfer_settled_v1
		`).Scan(&offset); err != nil {
			return false
		}
		return offset >= 5
	})
	waitFor(t, 15*time.Second, "all provider submissions", func() bool {
		return len(env.provider.submissionsSnapshot()) >= 8
	})

	raw := rec.RawNodes()
	filtered := make([]choreo.RawNode, 0, len(raw))
	for _, node := range raw {
		if node.FlowKey == "setup" {
			continue
		}
		filtered = append(filtered, node)
	}
	finalRec := choreo.NewRecorder()
	finalRec.AppendRaw(filtered...)
	if err := finalRec.WriteSnapshotOrRaw(outputPath); err != nil {
		t.Fatalf("write trace snapshot: %v", err)
	}
}

func publishStandaloneContract(t *testing.T, env *testEnv, transferID string, amount int64, flowKey string, settledAt time.Time) {
	t.Helper()
	contract := &contractsv1.TransferSettled{
		TransferId:      transferID,
		DebitAccountId:  "customer_funds:" + customerAID,
		CreditAccountId: "settlement_clearing:USD",
		AmountMinor:     amount,
		Currency:        "USD",
		SettledAt:       timestamppb.New(settledAt),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		t.Fatalf("marshal standalone contract: %v", err)
	}
	msg := message.NewMessage(uuid.NewString(), payload)
	envelope := cqrsmessaging.Envelope{
		Kind:        cqrsmessaging.KindEvent,
		Scope:       cqrsmessaging.ScopeContract,
		Type:        transferspublic.TopicTransferSettledV1,
		BC:          "transfers",
		ContentType: cqrsmessaging.ContentTypeProtobuf,
		Encryption:  cqrsmessaging.EncryptionNone,
	}
	if err := envelope.ApplyToMap(map[string]string(msg.Metadata)); err != nil {
		t.Fatalf("apply standalone envelope: %v", err)
	}
	msg.Metadata.Set(traceStandaloneMetadata, "TransfersContext")
	msg.Metadata.Set(traceFlowKeyMetadata, flowKey)
	publisher, err := transfermessaging.NewTopicPublisher(env.pool, "messaging", watermill.NopLogger{})
	if err != nil {
		t.Fatalf("create standalone publisher: %v", err)
	}
	defer func() { _ = publisher.Close() }()
	if err := publisher.Publish(transferspublic.TopicTransferSettledV1, msg); err != nil {
		t.Fatalf("publish standalone contract: %v", err)
	}
}

func publishTraceStandaloneV2Contract(t *testing.T, env *testEnv, transferID string, amount int64, flowKey string, settledAt time.Time) {
	t.Helper()
	contract := &contractsv2.TransferSettled{
		TransferId:        transferID,
		CustomerId:        customerAID,
		DebitAccount:      "customer_funds:" + customerAID,
		CreditAccount:     "settlement_clearing:USD",
		AmountMinor:       amount,
		Currency:          "USD",
		ProviderReference: "prov-ref-trace-" + transferID,
		ProviderEventId:   "evt-trace-" + transferID,
		SettledAt:         timestamppb.New(settledAt),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		t.Fatalf("marshal standalone v2 trace contract: %v", err)
	}
	msg := message.NewMessage(uuid.NewString(), payload)
	envelope := cqrsmessaging.Envelope{
		Kind:        cqrsmessaging.KindEvent,
		Scope:       cqrsmessaging.ScopeContract,
		Type:        transferspublic.TopicTransferSettledV2,
		BC:          "transfers",
		ContentType: cqrsmessaging.ContentTypeProtobuf,
		Encryption:  cqrsmessaging.EncryptionNone,
	}
	if err := envelope.ApplyToMap(map[string]string(msg.Metadata)); err != nil {
		t.Fatalf("apply standalone v2 trace envelope: %v", err)
	}
	msg.Metadata.Set(traceStandaloneMetadata, "TransfersContext")
	msg.Metadata.Set(traceFlowKeyMetadata, flowKey)
	publisher, err := transfermessaging.NewTopicPublisher(env.pool, "messaging", watermill.NopLogger{})
	if err != nil {
		t.Fatalf("create standalone v2 trace publisher: %v", err)
	}
	defer func() { _ = publisher.Close() }()
	if err := publisher.Publish(transferspublic.TopicTransferSettledV2, msg); err != nil {
		t.Fatalf("publish standalone v2 trace contract: %v", err)
	}
}

func waitSettled(t *testing.T, env *testEnv, transferID string, expectedNotifications int) {
	t.Helper()
	waitFor(t, 15*time.Second, "settled posting "+transferID, func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, transferID)
		return code == http.StatusOK
	})
	waitFor(t, 15*time.Second, "settled notification "+transferID, func() bool {
		return len(env.notifier.notificationsSnapshot()) >= expectedNotifications
	})
}
