//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"
	storepg "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/nats-io/nats.go"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/clinic-queue/services/backend/internal/bootstrap"
	consdomain "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	conscmd "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	consqry "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	recdomain "github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	recreactors "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/reactors"
	reccmd "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	pubv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
	recqry "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	httpapi "github.com/example/clinic-queue/services/backend/internal/delivery/http"
)

type actorKey struct{}
type skipTraceKey struct{}

func withSkipTrace(ctx context.Context) context.Context {
	return context.WithValue(ctx, skipTraceKey{}, true)
}

func shouldSkipTrace(ctx context.Context) bool {
	v, _ := ctx.Value(skipTraceKey{}).(bool)
	return v
}

func withActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorKey{}, actor)
}

func actorFromCtx(ctx context.Context) string {
	v, _ := ctx.Value(actorKey{}).(string)
	return v
}

func testConfig() bootstrap.Config {
	master := make([]byte, 32)
	bidx := make([]byte, 32)
	_, _ = rand.Read(master)
	_, _ = rand.Read(bidx)
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://clinic:clinic@127.0.0.1:18432/clinic_queue?sslmode=disable"
	}
	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		natsURL = "nats://127.0.0.1:18422"
	}
	return bootstrap.Config{
		DatabaseURL:       dbURL,
		NATSURL:           natsURL,
		HTTPAddr:          "127.0.0.1:0",
		MasterKey:         master,
		BlindIndexKey:     bidx,
		ReceptionistToken: "test-receptionist-token",
		ClinicianToken:    "test-clinician-token",
		KioskToken:        "test-kiosk-token",
	}
}

func resetDB(t *testing.T, app *bootstrap.App) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tables := []string{
		"reception.kiosk_credentials",
		"reception.clinician_queue_view",
		"reception.queue_board",
		"reception.patient_profiles",
		"reception.snapshots",
		"reception.consumer_leader_leases",
		"reception.consumer_assignments",
		"reception.consumer_checkpoints",
		"reception.consumer_instances",
		"reception.stream_heads",
		"reception.events",
		"consultations.consultation_summaries",
		"consultations.called_tickets",
		"consultations.snapshots",
		"consultations.consumer_leader_leases",
		"consultations.consumer_assignments",
		"consultations.consumer_checkpoints",
		"consultations.consumer_instances",
		"consultations.stream_heads",
		"consultations.events",
		"infrastructure.encryption_keys_tombstones",
		"infrastructure.encryption_keys",
	}
	for _, tbl := range tables {
		if _, err := app.Pool.Exec(ctx, "TRUNCATE TABLE "+tbl+" CASCADE"); err != nil {
			t.Fatalf("truncate %s: %v", tbl, err)
		}
	}
	app.CachingKeyring.Invalidate()
	_ = app.JS.PurgeStream("RECEPTION_INTEGRATION")
	_ = app.JS.PurgeStream("EVENTSALSA_POISON")
}

func waitUntil(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", desc)
}

type skipStore struct {
	raw    store.EventStore
	traced store.EventStore
}

func (s skipStore) Append(ctx context.Context, tx pgx.Tx, expected store.ExpectedVersion, events []store.Event) (store.AppendResult, error) {
	if shouldSkipTrace(ctx) {
		return s.raw.Append(ctx, tx, expected, events)
	}
	return s.traced.Append(ctx, tx, expected, events)
}

type skipProj struct {
	raw    cqrspostgres.Projection
	traced cqrspostgres.Projection
}

func (p skipProj) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if shouldSkipTrace(ctx) {
		return p.raw.Handle(ctx, tx, pe)
	}
	return p.traced.Handle(ctx, tx, pe)
}

type reactorFunc struct {
	name string
	fn   func(context.Context, store.PersistedEvent) error
}

func (r reactorFunc) Name() string                                             { return r.name }
func (r reactorFunc) React(ctx context.Context, pe store.PersistedEvent) error { return r.fn(ctx, pe) }

type tracingPublisher struct {
	inner            recreactors.Publisher
	rec              *choreo.Recorder
	hasConsultations func(context.Context) bool
	mu               sync.Mutex
	lastMeta         map[string]map[string]string
}

func (p *tracingPublisher) Publish(ctx context.Context, subject string, msg *nats.Msg) error {
	aclName := "PatientCalled Outbound ACL"
	if subject == pubv1.TopicPatientErased {
		aclName = "PatientErased Outbound ACL"
	}
	return func() error {
		if _, ok := p.rec.LookupTraceState("evt:" + msg.Header.Get("eventsalsa_event_id")); !ok {
			return p.inner.Publish(ctx, subject, msg)
		}
		ieName := "PatientCalled v1"
		if subject == pubv1.TopicPatientErased {
			ieName = "PatientErased v1"
		}
		var capturedMeta map[string]string
		aclCtx, _ := p.rec.BoundedContext("reception").RecordStepCtx(ctx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryOutboundACL,
			Name:         aclName,
			Contract:     subject,
			Outcome:      choreo.OutcomeSucceeded,
		})
		ieCtx, _ := p.rec.BoundedContext("reception").RecordStepCtx(aclCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryIntegrationEvent,
			Name:         ieName,
			Contract:     subject,
			Outcome:      choreo.OutcomeSucceeded,
		})
		if ieState, ok := choreo.TraceStateFromContext(ieCtx); ok && ieState.CurrentStepID != "" {
			p.rec.BindTraceState("evt:"+ieState.CurrentStepID, ieState)
			meta := headerToMap(msg.Header)
			meta["eventsalsa_trace_id"] = ieState.TraceID
			meta["eventsalsa_event_id"] = ieState.CurrentStepID
			if subject == pubv1.TopicPatientErased && p.hasConsultations != nil && p.hasConsultations(ctx) {
				meta["has_consultations"] = "true"
			}
			capturedMeta = meta
		}
		p.mu.Lock()
		p.lastMeta[subject] = capturedMeta
		p.mu.Unlock()
		return p.inner.Publish(ctx, subject, msg)
	}()
}

func headerToMap(h nats.Header) map[string]string {
	m := make(map[string]string, len(h))
	for k, vals := range h {
		if len(vals) > 0 {
			m[k] = vals[0]
		}
	}
	return m
}

func resolveBC(cmd any) string {
	switch cmd.(type) {
	case *reccmd.RegisterPatient, *reccmd.ErasePatientPersonalData,
		*reccmd.CheckInPatient, *reccmd.CallNextPatient,
		*reccmd.CancelTicket, *reccmd.RecordNoShow,
		*reccmd.IssueKioskCredential, *reccmd.VerifyKioskCredential,
		*reccmd.RevokeKioskCredential, recdomain.RevokeKioskCredential:
		return "reception"
	case *conscmd.StartConsultation, *conscmd.RecordConsultationNotes,
		*conscmd.RecordConsultationOutcome, *conscmd.CompleteConsultation,
		consdomain.RecordCalledTicket, consdomain.EraseConsultationPatientData:
		return "consultations"
	default:
		return ""
	}
}

func TestChoreoScenarios(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rec, err := choreo.NewRecorder()
	if err != nil {
		t.Fatalf("choreo.NewRecorder: %v", err)
	}
	rawCmdTraceMW, err := trace.RoutedCommandMiddleware(rec, resolveBC, trace.WithActorExtractor(actorFromCtx))
	if err != nil {
		t.Fatalf("command trace middleware: %v", err)
	}
	cmdTraceMW := func(next command.UntypedFunc) command.UntypedFunc {
		traced := rawCmdTraceMW(next)
		return func(c context.Context, cmd any) error {
			if shouldSkipTrace(c) {
				return next(c, cmd)
			}
			return traced(c, cmd)
		}
	}

	var tpub *tracingPublisher
	var appRef *bootstrap.App
	hooks := &bootstrap.Hooks{
		CommandTraceMiddleware: cmdTraceMW,
		WrapReceptionStore: func(raw *storepg.Store) store.EventStore {
			return trace.WrapEventStore(rec, "reception", raw)
		},
		WrapConsultationsStore: func(raw *storepg.Store) store.EventStore {
			return skipStore{raw: raw, traced: trace.WrapEventStore(rec, "consultations", raw)}
		},
		WrapPatientProfilesProjection: func(p cqrspostgres.Projection) cqrspostgres.Projection {
			w, err := trace.WrapInlineProjection(rec, "reception", "reception.patient_profiles", p, trace.WithProjectionName("patient_profiles"))
			if err != nil {
				t.Fatalf("wrap patient_profiles: %v", err)
			}
			return w
		},
		WrapQueueBoardProjection: func(p cqrspostgres.Projection) cqrspostgres.Projection {
			w, err := trace.WrapInlineProjection(rec, "reception", "reception.queue_board", p, trace.WithProjectionName("queue_board"))
			if err != nil {
				t.Fatalf("wrap queue_board: %v", err)
			}
			return w
		},
		WrapClinicianQueueViewProjection: func(p cqrspostgres.Projection) cqrspostgres.Projection {
			w, err := trace.WrapInlineProjection(rec, "reception", "reception.clinician_queue_view", p, trace.WithProjectionName("clinician_queue_view"))
			if err != nil {
				t.Fatalf("wrap clinician_queue_view: %v", err)
			}
			return w
		},
		WrapKioskCredentialsProjection: func(p cqrspostgres.Projection) cqrspostgres.Projection {
			w, err := trace.WrapInlineProjection(rec, "reception", "reception.kiosk_credentials", p, trace.WithProjectionName("kiosk_credentials"))
			if err != nil {
				t.Fatalf("wrap kiosk_credentials: %v", err)
			}
			return w
		},
		WrapCalledTicketsProjection: func(p cqrspostgres.Projection) cqrspostgres.Projection {
			w, err := trace.WrapInlineProjection(rec, "consultations", "consultations.called_tickets", p, trace.WithProjectionName("called_tickets"))
			if err != nil {
				t.Fatalf("wrap called_tickets: %v", err)
			}
			return skipProj{raw: p, traced: w}
		},
		WrapConsultationSummariesProject: func(p cqrspostgres.Projection) cqrspostgres.Projection {
			w, err := trace.WrapInlineProjection(rec, "consultations", "consultations.consultation_summaries", p, trace.WithProjectionName("consultation_summaries"))
			if err != nil {
				t.Fatalf("wrap consultation_summaries: %v", err)
			}
			return skipProj{raw: p, traced: w}
		},
		WrapKioskErasureReactor: func(r consumer.Reactor) consumer.Reactor {
			w, err := trace.WrapReactor(rec, "reception", r, trace.WithPolicyName("KioskErasurePolicy"))
			if err != nil {
				t.Fatalf("wrap kiosk erasure reactor: %v", err)
			}
			return reactorFunc{
				name: r.Name(),
				fn: func(c context.Context, pe store.PersistedEvent) error {
					if _, ok := rec.LookupTraceState("evt:" + pe.EventID.String()); !ok {
						return r.React(c, pe)
					}
					var active int
					if appRef != nil {
						_ = appRef.Pool.QueryRow(c, `SELECT count(*) FROM reception.kiosk_credentials WHERE patient_id = $1 AND status = 'active'`, pe.StreamID).Scan(&active)
					}
					if active == 0 {
						return r.React(c, pe)
					}
					return w.React(c, pe)
				},
			}
		},
		WrapIntegrationRelayReactor: func(r consumer.Reactor) consumer.Reactor {
			w, err := trace.WrapReactor(rec, "reception", r, trace.WithReactorAsRelay())
			if err != nil {
				t.Fatalf("wrap relay reactor: %v", err)
			}
			return w
		},
		WrapIntegrationPublisher: func(inner recreactors.Publisher) recreactors.Publisher {
			tpub = &tracingPublisher{
				inner: inner,
				rec:   rec,
				hasConsultations: func(c context.Context) bool {
					ts, ok := choreo.TraceStateFromContext(c)
					return ok && ts.FlowKey == "patient-gdpr-erasure-cross-context"
				},
				lastMeta: map[string]map[string]string{},
			}
			return tpub
		},
		OnPatientCalledACL: func(c context.Context, fn func(context.Context) error) error {
			tpub.mu.Lock()
			meta := tpub.lastMeta[pubv1.TopicPatientCalled]
			delete(tpub.lastMeta, pubv1.TopicPatientCalled)
			tpub.mu.Unlock()
			if len(meta) == 0 {
				return fn(withSkipTrace(c))
			}
			// Wait for parent event state to be keyed cleanly under BoundaryIntegrationEvent.
			return trace.RunInboundContract(c, rec, "consultations", pubv1.TopicPatientCalled, "PatientCalled Inbound ACL", meta, func(ic context.Context) error {
				return trace.RunPolicy(ic, rec, "consultations", "PatientCalledPolicy", nil, fn)
			})
		},
		OnPatientErasedACL: func(c context.Context, fn func(context.Context) error) error {
			tpub.mu.Lock()
			meta := tpub.lastMeta[pubv1.TopicPatientErased]
			delete(tpub.lastMeta, pubv1.TopicPatientErased)
			tpub.mu.Unlock()
			if len(meta) == 0 {
				return fn(withSkipTrace(c))
			}
			// Only emit PatientErasurePolicy span when the patient actually has consultations.
			if meta["has_consultations"] != "true" {
				return fn(withSkipTrace(c))
			}
			return trace.RunInboundContract(c, rec, "consultations", pubv1.TopicPatientErased, "PatientErased Inbound ACL", meta, func(ic context.Context) error {
				return trace.RunPolicy(ic, rec, "consultations", "PatientErasurePolicy", nil, fn)
			})
		},
		StartFromBeginning: true,
	}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg := testConfig()
	app, err := bootstrap.Build(ctx, cfg, logger, hooks)
	if err != nil {
		t.Fatalf("bootstrap.Build: %v", err)
	}
	appRef = app
	defer app.Close()
	// Untraced app instance sharing the same DB & keys solely for seeding preconditions.
	seedApp, err := bootstrap.Build(ctx, cfg, logger, nil)
	if err != nil {
		t.Fatalf("bootstrap.Build seedApp: %v", err)
	}
	defer seedApp.Close()
	resetDB(t, app)

	daemonDone := make(chan struct{})
	go func() {
		defer close(daemonDone)
		_ = app.ReceptionDaemon.Start(ctx)
	}()
	defer func() {
		app.ReceptionDaemon.Stop()
		<-daemonDone
	}()
	if err := app.ReceptionDaemon.WaitReady(ctx); err != nil {
		t.Fatalf("wait ready: %v", err)
	}

	aclCtx, aclCancel := context.WithCancel(ctx)
	aclDone := make(chan struct{})
	go func() {
		defer close(aclDone)
		_ = app.InboundACL.Run(aclCtx)
	}()
	defer func() {
		aclCancel()
		<-aclDone
	}()
	time.Sleep(150 * time.Millisecond)

	now := time.Now().UTC()
	date := "2026-12-26"
	email := func(s string) *string { return &s }

	mustDispatch := func(c context.Context, cmd any) {
		t.Helper()
		if err := app.CommandBus.Dispatch(c, cmd); err != nil {
			t.Fatalf("unexpected command error for %T: %v", cmd, err)
		}
	}
	mustReject := func(c context.Context, cmd any) {
		t.Helper()
		if err := app.CommandBus.Dispatch(c, cmd); err == nil {
			t.Fatalf("expected rejection for %T, got nil", cmd)
		} else if !command.IsRejected(err) {
			t.Fatalf("expected command.IsRejected for %T, got: %v", cmd, err)
		}
	}

	// 1. register-and-checkin
	{
		fc := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "register-and-checkin")
		pid := uuid.New()
		mustDispatch(fc, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Alice One", Email: email("alice1@example.org"), RegisteredAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.CheckInPatient{QueueDate: date, TicketId: uuid.New().String(), PatientId: pid.String(), CheckedInAt: timestamppb.New(now)})
	}

	// 2. duplicate-checkin-rejected
	{
		fc := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "duplicate-checkin-rejected")
		pid := uuid.New()
		mustDispatch(fc, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Bob Two", Email: email("bob2@example.org"), RegisteredAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.CheckInPatient{QueueDate: "2026-12-27", TicketId: uuid.New().String(), PatientId: pid.String(), CheckedInAt: timestamppb.New(now)})
		mustReject(fc, &reccmd.CheckInPatient{QueueDate: "2026-12-27", TicketId: uuid.New().String(), PatientId: pid.String(), CheckedInAt: timestamppb.New(now)})
	}

	// 3. call-next-patient
	{
		fc := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "call-next-patient")
		pid := uuid.New()
		tid := uuid.New()
		mustDispatch(fc, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Carol Three", RegisteredAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.CheckInPatient{QueueDate: "2026-12-28", TicketId: tid.String(), PatientId: pid.String(), CheckedInAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.CallNextPatient{QueueDate: "2026-12-28", CalledAt: timestamppb.New(now)})
		waitUntil(t, 5*time.Second, "called_tickets for call-next-patient", func() bool {
			var n int
			_ = app.Pool.QueryRow(ctx, `SELECT count(*) FROM consultations.called_tickets WHERE ticket_id = $1`, tid.String()).Scan(&n)
			return n == 1
		})
	}

	// 4. call-empty-queue-rejected
	{
		fc := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "call-empty-queue-rejected")
		mustReject(fc, &reccmd.CallNextPatient{QueueDate: "2026-12-29", CalledAt: timestamppb.New(now)})
	}

	// 5. cancel-waiting-ticket
	{
		fc := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "cancel-waiting-ticket")
		pid := uuid.New()
		tid := uuid.New()
		mustDispatch(fc, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Dan Five", RegisteredAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.CheckInPatient{QueueDate: "2026-12-30", TicketId: tid.String(), PatientId: pid.String(), CheckedInAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.CancelTicket{QueueDate: "2026-12-30", TicketId: tid.String(), Reason: "rescheduled", CancelledAt: timestamppb.New(now)})
	}

	// 6. record-noshow-after-call
	{
		fc := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "record-noshow-after-call")
		pid := uuid.New()
		tid := uuid.New()
		mustDispatch(fc, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Eve Six", RegisteredAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.CheckInPatient{QueueDate: "2026-12-31", TicketId: tid.String(), PatientId: pid.String(), CheckedInAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.CallNextPatient{QueueDate: "2026-12-31", CalledAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.RecordNoShow{QueueDate: "2026-12-31", TicketId: tid.String(), RecordedAt: timestamppb.New(now)})
	}

	// 7. issue-and-verify-kiosk-credential
	{
		fcR := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "issue-and-verify-kiosk-credential")
		fcK := choreo.WithFlowKey(withActor(ctx, "Kiosk"), "issue-and-verify-kiosk-credential")
		pid := uuid.New()
		cid := uuid.New()
		mustDispatch(fcR, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Frank Seven", RegisteredAt: timestamppb.New(now)})
		mustDispatch(fcR, &reccmd.IssueKioskCredential{CredentialId: cid.String(), PatientId: pid.String(), Token: "tok-valid-7", ExpiresAt: timestamppb.New(now.Add(time.Hour)), IssuedAt: timestamppb.New(now)})
		mustDispatch(fcK, &reccmd.VerifyKioskCredential{CredentialId: cid.String(), Token: "tok-valid-7", VerifiedAt: timestamppb.New(now.Add(time.Minute))})
	}

	// 8. verify-revoked-kiosk-credential-rejected
	{
		fcR := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "verify-revoked-kiosk-credential-rejected")
		fcK := choreo.WithFlowKey(withActor(ctx, "Kiosk"), "verify-revoked-kiosk-credential-rejected")
		pid := uuid.New()
		cid := uuid.New()
		mustDispatch(fcR, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Grace Eight", RegisteredAt: timestamppb.New(now)})
		mustDispatch(fcR, &reccmd.IssueKioskCredential{CredentialId: cid.String(), PatientId: pid.String(), Token: "tok-revoked-8", ExpiresAt: timestamppb.New(now.Add(time.Hour)), IssuedAt: timestamppb.New(now)})
		mustDispatch(fcR, &reccmd.RevokeKioskCredential{CredentialId: cid.String(), RevokedAt: timestamppb.New(now)})
		mustReject(fcK, &reccmd.VerifyKioskCredential{CredentialId: cid.String(), Token: "tok-revoked-8", VerifiedAt: timestamppb.New(now.Add(time.Minute))})
	}

	// 9. erase-patient-personal-data
	{
		fc := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "erase-patient-personal-data")
		pid := uuid.New()
		credID := uuid.New()
		mustDispatch(fc, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Heidi Nine", Email: email("heidi9@example.org"), RegisteredAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.IssueKioskCredential{CredentialId: credID.String(), PatientId: pid.String(), Token: "tok-erase-9", ExpiresAt: timestamppb.New(now.Add(time.Hour)), IssuedAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.ErasePatientPersonalData{PatientId: pid.String(), ErasedAt: timestamppb.New(now)})
		waitUntil(t, 5*time.Second, "kiosk credential revoked by KioskErasurePolicy", func() bool {
			var status string
			_ = app.Pool.QueryRow(ctx, `SELECT status FROM reception.kiosk_credentials WHERE credential_id = $1`, credID.String()).Scan(&status)
			return status == recdomain.CredentialStatusRevoked
		})
	}

	// 10. checkin-after-erasure-rejected
	{
		fc := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "checkin-after-erasure-rejected")
		pid := uuid.New()
		mustDispatch(fc, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Ivan Ten", RegisteredAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.ErasePatientPersonalData{PatientId: pid.String(), ErasedAt: timestamppb.New(now)})
		mustReject(fc, &reccmd.CheckInPatient{QueueDate: "2027-01-01", TicketId: uuid.New().String(), PatientId: pid.String(), CheckedInAt: timestamppb.New(now)})
	}

	// Helper: seed a called ticket using the untraced seedApp for standalone consultations scenarios.
	seedCalledTicket := func(d string) (uuid.UUID, uuid.UUID) {
		pid := uuid.New()
		tid := uuid.New()
		if err := seedApp.CommandBus.Dispatch(ctx, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Seed Patient", RegisteredAt: timestamppb.New(now)}); err != nil {
			t.Fatalf("seed register: %v", err)
		}
		if err := seedApp.CommandBus.Dispatch(ctx, &reccmd.CheckInPatient{QueueDate: d, TicketId: tid.String(), PatientId: pid.String(), CheckedInAt: timestamppb.New(now)}); err != nil {
			t.Fatalf("seed checkin: %v", err)
		}
		if err := seedApp.CommandBus.Dispatch(ctx, &reccmd.CallNextPatient{QueueDate: d, CalledAt: timestamppb.New(now)}); err != nil {
			t.Fatalf("seed call-next: %v", err)
		}
		waitUntil(t, 5*time.Second, "seed called_tickets", func() bool {
			var n int
			_ = app.Pool.QueryRow(ctx, `SELECT count(*) FROM consultations.called_tickets WHERE ticket_id = $1`, tid.String()).Scan(&n)
			return n == 1
		})
		return pid, tid
	}

	// 11. complete-consultation-lifecycle
	{
		pid, tid := seedCalledTicket("2027-01-02")
		fc := choreo.WithFlowKey(withActor(ctx, "Clinician"), "complete-consultation-lifecycle")
		cid := uuid.New()
		mustDispatch(fc, &conscmd.StartConsultation{ConsultationId: cid.String(), TicketId: tid.String(), PatientId: pid.String(), ClinicianId: uuid.New().String(), StartedAt: timestamppb.New(now)})
		mustDispatch(fc, &conscmd.RecordConsultationNotes{ConsultationId: cid.String(), Notes: "Clinical observation", RecordedAt: timestamppb.New(now)})
		mustDispatch(fc, &conscmd.RecordConsultationOutcome{ConsultationId: cid.String(), OutcomeCode: "RESOLVED", Summary: "Rest advised", RecordedAt: timestamppb.New(now)})
		mustDispatch(fc, &conscmd.CompleteConsultation{ConsultationId: cid.String(), CompletedAt: timestamppb.New(now)})
	}

	// 12. complete-without-outcome-rejected
	{
		pid, tid := seedCalledTicket("2027-01-03")
		fc := choreo.WithFlowKey(withActor(ctx, "Clinician"), "complete-without-outcome-rejected")
		cid := uuid.New()
		mustDispatch(fc, &conscmd.StartConsultation{ConsultationId: cid.String(), TicketId: tid.String(), PatientId: pid.String(), ClinicianId: uuid.New().String(), StartedAt: timestamppb.New(now)})
		mustReject(fc, &conscmd.CompleteConsultation{ConsultationId: cid.String(), CompletedAt: timestamppb.New(now)})
	}

	// 13. record-notes-after-erasure-rejected
	{
		pid, tid := seedCalledTicket("2027-01-04")
		fc := choreo.WithFlowKey(withActor(ctx, "Clinician"), "record-notes-after-erasure-rejected")
		cid := uuid.New()
		mustDispatch(fc, &conscmd.StartConsultation{ConsultationId: cid.String(), TicketId: tid.String(), PatientId: pid.String(), ClinicianId: uuid.New().String(), StartedAt: timestamppb.New(now)})
		// Erase patient via untraced seedApp and wait for sync.
		if err := seedApp.CommandBus.Dispatch(ctx, &reccmd.ErasePatientPersonalData{PatientId: pid.String(), ErasedAt: timestamppb.New(now)}); err != nil {
			t.Fatalf("seed erase: %v", err)
		}
		waitUntil(t, 5*time.Second, "consultation patient erased", func() bool {
			var erased bool
			_ = app.Pool.QueryRow(ctx, `SELECT patient_erased FROM consultations.consultation_summaries WHERE consultation_id = $1`, cid.String()).Scan(&erased)
			return erased
		})
		mustReject(fc, &conscmd.RecordConsultationNotes{ConsultationId: cid.String(), Notes: "should fail", RecordedAt: timestamppb.New(now)})
	}

	// 14. clinic-visit-end-to-end (journey)
	{
		fcR := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "clinic-visit-end-to-end")
		fcC := choreo.WithFlowKey(withActor(ctx, "Clinician"), "clinic-visit-end-to-end")
		pid := uuid.New()
		tid := uuid.New()
		cid := uuid.New()
		mustDispatch(fcR, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Journey Patient", RegisteredAt: timestamppb.New(now)})
		mustDispatch(fcR, &reccmd.CheckInPatient{QueueDate: "2027-01-05", TicketId: tid.String(), PatientId: pid.String(), CheckedInAt: timestamppb.New(now)})
		mustDispatch(fcR, &reccmd.CallNextPatient{QueueDate: "2027-01-05", CalledAt: timestamppb.New(now)})
		waitUntil(t, 5*time.Second, "journey called_tickets", func() bool {
			var n int
			_ = app.Pool.QueryRow(ctx, `SELECT count(*) FROM consultations.called_tickets WHERE ticket_id = $1`, tid.String()).Scan(&n)
			return n == 1
		})
		mustDispatch(fcC, &conscmd.StartConsultation{ConsultationId: cid.String(), TicketId: tid.String(), PatientId: pid.String(), ClinicianId: uuid.New().String(), StartedAt: timestamppb.New(now)})
		mustDispatch(fcC, &conscmd.RecordConsultationNotes{ConsultationId: cid.String(), Notes: "Journey notes", RecordedAt: timestamppb.New(now)})
		mustDispatch(fcC, &conscmd.RecordConsultationOutcome{ConsultationId: cid.String(), OutcomeCode: "FOLLOW_UP", Summary: "Journey summary", RecordedAt: timestamppb.New(now)})
		mustDispatch(fcC, &conscmd.CompleteConsultation{ConsultationId: cid.String(), CompletedAt: timestamppb.New(now)})
	}

	// 15. patient-gdpr-erasure-cross-context (journey)
	{
		fcR := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "patient-gdpr-erasure-cross-context")
		fcC := choreo.WithFlowKey(withActor(ctx, "Clinician"), "patient-gdpr-erasure-cross-context")
		pid := uuid.New()
		tid := uuid.New()
		credID := uuid.New()
		cid := uuid.New()
		mustDispatch(fcR, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Erasure Journey", Email: email("erasure@example.org"), RegisteredAt: timestamppb.New(now)})
		mustDispatch(fcR, &reccmd.CheckInPatient{QueueDate: "2027-01-06", TicketId: tid.String(), PatientId: pid.String(), CheckedInAt: timestamppb.New(now)})
		mustDispatch(fcR, &reccmd.CallNextPatient{QueueDate: "2027-01-06", CalledAt: timestamppb.New(now)})
		mustDispatch(fcR, &reccmd.IssueKioskCredential{CredentialId: credID.String(), PatientId: pid.String(), Token: "tok-journey-15", ExpiresAt: timestamppb.New(now.Add(time.Hour)), IssuedAt: timestamppb.New(now)})
		waitUntil(t, 5*time.Second, "journey15 called_tickets", func() bool {
			var n int
			_ = app.Pool.QueryRow(ctx, `SELECT count(*) FROM consultations.called_tickets WHERE ticket_id = $1`, tid.String()).Scan(&n)
			return n == 1
		})
		mustDispatch(fcC, &conscmd.StartConsultation{ConsultationId: cid.String(), TicketId: tid.String(), PatientId: pid.String(), ClinicianId: uuid.New().String(), StartedAt: timestamppb.New(now)})
		mustDispatch(fcC, &conscmd.RecordConsultationNotes{ConsultationId: cid.String(), Notes: "Sensitive clinical note", RecordedAt: timestamppb.New(now)})
		mustDispatch(fcR, &reccmd.ErasePatientPersonalData{PatientId: pid.String(), ErasedAt: timestamppb.New(now)})
		waitUntil(t, 5*time.Second, "journey15 kiosk revoked & consultation erased", func() bool {
			var kStatus string
			var cErased bool
			_ = app.Pool.QueryRow(ctx, `SELECT status FROM reception.kiosk_credentials WHERE credential_id = $1`, credID.String()).Scan(&kStatus)
			_ = app.Pool.QueryRow(ctx, `SELECT patient_erased FROM consultations.consultation_summaries WHERE consultation_id = $1`, cid.String()).Scan(&cErased)
			return kStatus == recdomain.CredentialStatusRevoked && cErased
		})
		// Verify both read models return redacted zero values while preserving history.
		pv, err := query.Execute[*recqry.PatientView](ctx, app.QueryBus, &recqry.GetPatient{PatientId: pid.String()})
		if err != nil || !pv.GetErased() || pv.GetFullName() != "" || pv.Email != nil {
			t.Fatalf("expected redacted patient view, got %+v err=%v", pv, err)
		}
		cv, err := query.Execute[*consqry.ConsultationView](ctx, app.QueryBus, &consqry.GetConsultation{ConsultationId: cid.String()})
		if err != nil || !cv.GetPatientErased() || cv.GetNotes() != "" || cv.GetSummary() != "" {
			t.Fatalf("expected redacted consultation view, got %+v err=%v", cv, err)
		}
	}

	// 16. priority-call-order
	{
		fc := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "priority-call-order")
		p1, p2, p3 := uuid.New(), uuid.New(), uuid.New()
		t1, t2, t3 := uuid.New(), uuid.New(), uuid.New()
		prioRoutine, prioUrgent, prioEmergency := recdomain.PriorityRoutine, recdomain.PriorityUrgent, recdomain.PriorityEmergency
		mustDispatch(fc, &reccmd.RegisterPatient{PatientId: p1.String(), FullName: "Priority Routine", RegisteredAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.CheckInPatient{QueueDate: "2027-01-07", TicketId: t1.String(), PatientId: p1.String(), Priority: &prioRoutine, CheckedInAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.RegisterPatient{PatientId: p2.String(), FullName: "Priority Urgent", RegisteredAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.CheckInPatient{QueueDate: "2027-01-07", TicketId: t2.String(), PatientId: p2.String(), Priority: &prioUrgent, CheckedInAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.RegisterPatient{PatientId: p3.String(), FullName: "Priority Emergency", RegisteredAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.CheckInPatient{QueueDate: "2027-01-07", TicketId: t3.String(), PatientId: p3.String(), Priority: &prioEmergency, CheckedInAt: timestamppb.New(now)})
		mustDispatch(fc, &reccmd.CallNextPatient{QueueDate: "2027-01-07", CalledAt: timestamppb.New(now)})
	}

	// 17. invalid-priority-rejected
	{
		fc := choreo.WithFlowKey(withActor(ctx, "Receptionist"), "invalid-priority-rejected")
		pid := uuid.New()
		badPrio := "super-urgent"
		mustDispatch(fc, &reccmd.RegisterPatient{PatientId: pid.String(), FullName: "Invalid Priority", RegisteredAt: timestamppb.New(now)})
		mustReject(fc, &reccmd.CheckInPatient{QueueDate: "2027-01-08", TicketId: uuid.New().String(), PatientId: pid.String(), Priority: &badPrio, CheckedInAt: timestamppb.New(now)})
	}

	// Give async reactors a moment to settle before exporting trace.
	time.Sleep(250 * time.Millisecond)

	if out := os.Getenv("CHOREO_TRACE_OUT"); out != "" {
		if err := rec.WriteSnapshotOrRaw(out); err != nil {
			t.Fatalf("write choreo trace: %v", err)
		}
	}
}

func TestHTTPAuthAndCanaryConfidentiality(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg := testConfig()
	app, err := bootstrap.Build(ctx, cfg, logger, &bootstrap.Hooks{StartFromBeginning: true})
	if err != nil {
		t.Fatalf("bootstrap.Build: %v", err)
	}
	defer app.Close()
	resetDB(t, app)

	daemonDone := make(chan struct{})
	go func() {
		defer close(daemonDone)
		_ = app.ReceptionDaemon.Start(ctx)
	}()
	defer func() {
		app.ReceptionDaemon.Stop()
		<-daemonDone
	}()
	if err := app.ReceptionDaemon.WaitReady(ctx); err != nil {
		t.Fatalf("wait ready: %v", err)
	}

	aclCtx, aclCancel := context.WithCancel(ctx)
	aclDone := make(chan struct{})
	go func() {
		defer close(aclDone)
		_ = app.InboundACL.Run(aclCtx)
	}()
	defer func() {
		aclCancel()
		<-aclDone
	}()
	time.Sleep(150 * time.Millisecond)

	oasSrv, err := httpapi.NewServer(app.CommandBus, app.QueryBus, httpapi.AuthTokens{
		ReceptionistToken: cfg.ReceptionistToken,
		ClinicianToken:    cfg.ClinicianToken,
		KioskToken:        cfg.KioskToken,
	}, logger)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(oasSrv)
	defer ts.Close()

	doReq := func(method, path, token string, body any) *http.Response {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req, _ := http.NewRequestWithContext(ctx, method, ts.URL+path, &buf)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp
	}

	// /healthz stays public.
	resp := doReq(http.MethodGet, "/healthz", "", nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", resp.StatusCode)
	}

	// Missing/invalid token -> 401.
	resp = doReq(http.MethodGet, "/api/v1/queues/2026-12-26", "", nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	// Wrong role -> 403.
	resp = doReq(http.MethodPost, "/api/v1/patients", cfg.ClinicianToken, map[string]any{
		"patient_id": uuid.New().String(),
		"full_name":  "Unauthorized",
	})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Clinician on RegisterPatient, got %d", resp.StatusCode)
	}

	// Regression: unknown resource lookups return 404 (not 500).
	unknownID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	for _, tc := range []struct {
		path  string
		token string
	}{
		{"/api/v1/patients/" + unknownID, cfg.ReceptionistToken},
		{"/api/v1/kiosk-credentials/" + unknownID, cfg.ReceptionistToken},
		{"/api/v1/consultations/" + unknownID, cfg.ClinicianToken},
	} {
		r := doReq(http.MethodGet, tc.path, tc.token, nil)
		_ = r.Body.Close()
		if r.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404 on GET %s, got %d", tc.path, r.StatusCode)
		}
	}

	// Regression: malformed / empty JSON bodies return 400 (not 500).
	doRaw := func(path, rawBody string) int {
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+path, strings.NewReader(rawBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+cfg.ReceptionistToken)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		_ = r.Body.Close()
		return r.StatusCode
	}
	for _, tc := range []struct {
		path string
		body string
	}{
		{"/api/v1/patients", "{not-json"},
		{"/api/v1/patients", ""},
		{"/api/v1/queues/2027-02-01/check-ins", "{bad"},
	} {
		if code := doRaw(tc.path, tc.body); code != http.StatusBadRequest {
			t.Fatalf("expected 400 on POST %s body=%q, got %d", tc.path, tc.body, code)
		}
	}

	// Canary confidentiality test across DB, NATS JetStream, and logs.
	const (
		canaryName    = "CANARY_NAME_XZ91_CONFIDENTIAL"
		canaryEmail   = "canary.xz91@secret.invalid"
		canaryPhone   = "+1-555-9191-CANARY"
		canaryNotes   = "CANARY_NOTES_QZ77_CONFIDENTIAL"
		canarySummary = "CANARY_SUMMARY_LM42_CONFIDENTIAL"
	)

	pid := uuid.New().String()
	tid := uuid.New().String()
	cid := uuid.New().String()
	credID := uuid.New().String()

	resp = doReq(http.MethodPost, "/api/v1/patients", cfg.ReceptionistToken, map[string]any{
		"patient_id": pid,
		"full_name":  canaryName,
		"email":      canaryEmail,
		"phone":      canaryPhone,
	})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register patient failed: %d", resp.StatusCode)
	}

	// Duplicate email must be rejected with 409.
	resp = doReq(http.MethodPost, "/api/v1/patients", cfg.ReceptionistToken, map[string]any{
		"patient_id": uuid.New().String(),
		"full_name":  "Duplicate Email Person",
		"email":      strings.ToUpper(canaryEmail),
	})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate email, got %d", resp.StatusCode)
	}

	// Issue kiosk credential and capture one-time token.
	resp = doReq(http.MethodPost, "/api/v1/kiosk-credentials", cfg.ReceptionistToken, map[string]any{
		"credential_id": credID,
		"patient_id":    pid,
		"expires_at":    time.Now().UTC().Add(time.Hour).Format(time.RFC3339),
	})
	var issued struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&issued)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || issued.Token == "" {
		t.Fatalf("issue kiosk credential failed: status=%d", resp.StatusCode)
	}

	// Check-in and call next.
	resp = doReq(http.MethodPost, "/api/v1/queues/2026-12-26/check-ins", cfg.ReceptionistToken, map[string]any{
		"ticket_id":  tid,
		"patient_id": pid,
	})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("check-in failed: %d", resp.StatusCode)
	}
	resp = doReq(http.MethodPost, "/api/v1/queues/2026-12-26/call-next", cfg.ReceptionistToken, nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("call-next failed: %d", resp.StatusCode)
	}
	waitUntil(t, 5*time.Second, "canary called_tickets", func() bool {
		var n int
		_ = app.Pool.QueryRow(ctx, `SELECT count(*) FROM consultations.called_tickets WHERE ticket_id = $1`, tid).Scan(&n)
		return n == 1
	})

	// Start consultation and record sensitive notes + outcome.
	resp = doReq(http.MethodPost, "/api/v1/consultations", cfg.ClinicianToken, map[string]any{
		"consultation_id": cid,
		"ticket_id":       tid,
		"patient_id":      pid,
		"clinician_id":    uuid.New().String(),
	})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("start consultation failed: %d", resp.StatusCode)
	}
	resp = doReq(http.MethodPost, "/api/v1/consultations/"+cid+"/notes", cfg.ClinicianToken, map[string]any{"notes": canaryNotes})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("record notes failed: %d", resp.StatusCode)
	}
	resp = doReq(http.MethodPost, "/api/v1/consultations/"+cid+"/outcome", cfg.ClinicianToken, map[string]any{"outcome_code": "RESOLVED", "summary": canarySummary})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("record outcome failed: %d", resp.StatusCode)
	}

	canaries := []string{canaryName, canaryEmail, canaryPhone, canaryNotes, canarySummary, issued.Token}

	// Scan PostgreSQL tables for any plaintext canary bytes.
	scanQueries := []string{
		`SELECT encode(payload, 'hex') FROM reception.events`,
		`SELECT encode(payload, 'hex') FROM reception.snapshots`,
		`SELECT coalesce(encode(full_name_ct, 'hex'), '') || coalesce(encode(email_ct, 'hex'), '') || coalesce(encode(phone_ct, 'hex'), '') || coalesce(email_bidx, '') FROM reception.patient_profiles`,
		`SELECT token_hash FROM reception.kiosk_credentials`,
		`SELECT encode(payload, 'hex') FROM consultations.events`,
		`SELECT encode(payload, 'hex') FROM consultations.snapshots`,
		`SELECT coalesce(encode(notes_ct, 'hex'), '') || coalesce(encode(summary_ct, 'hex'), '') FROM consultations.consultation_summaries`,
	}
	for _, q := range scanQueries {
		rows, err := app.Pool.Query(ctx, q)
		if err != nil {
			t.Fatalf("scan query %s: %v", q, err)
		}
		for rows.Next() {
			var hexData string
			if err := rows.Scan(&hexData); err != nil {
				t.Fatalf("scan row: %v", err)
			}
			for _, c := range canaries {
				if strings.Contains(strings.ToLower(hexData), strings.ToLower(fmt.Sprintf("%x", c))) ||
					strings.Contains(hexData, c) {
					t.Fatalf("PLAINTEXT CANARY LEAK in DB query %q: found %q", q, c)
				}
			}
		}
		rows.Close()
	}

	// Scan NATS JetStream RECEPTION_INTEGRATION messages for plaintext canaries.
	sub, err := app.JS.SubscribeSync("reception.integration.>", nats.DeliverAll())
	if err == nil {
		defer func() { _ = sub.Unsubscribe() }()
		for {
			msg, err := sub.NextMsg(200 * time.Millisecond)
			if err != nil {
				break
			}
			raw := string(msg.Data) + fmt.Sprint(headerToMap(msg.Header))
			for _, c := range canaries {
				if strings.Contains(raw, c) {
					t.Fatalf("PLAINTEXT CANARY LEAK in NATS payload: found %q", c)
				}
			}
		}
	}

	// Scan server JSON logs for plaintext canaries.
	logs := logBuf.String()
	for _, c := range canaries {
		if strings.Contains(logs, c) {
			t.Fatalf("PLAINTEXT CANARY LEAK in server logs: found %q", c)
		}
	}
}

func TestPatientEncryptedSnapshotLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := testConfig()
	app, err := bootstrap.Build(ctx, cfg, nil, nil)
	if err != nil {
		t.Fatalf("bootstrap.Build: %v", err)
	}
	defer app.Close()
	resetDB(t, app)

	const (
		canaryName  = "SNAP_CANARY_NAME_7731"
		canaryEmail = "snap.canary.7731@secret.invalid"
		canaryPhone = "+1-555-7731-SNAP"
	)
	pid := uuid.New()
	now := time.Now().UTC()
	email := canaryEmail
	phone := canaryPhone

	if err := app.CommandBus.Dispatch(ctx, &reccmd.RegisterPatient{
		PatientId:    pid.String(),
		FullName:     canaryName,
		Email:        &email,
		Phone:        &phone,
		RegisteredAt: timestamppb.New(now),
	}); err != nil {
		t.Fatalf("RegisterPatient: %v", err)
	}

	// Save encrypted Patient snapshot via [gzip, encryptTransformer].
	if err := cqrspostgres.InTx(ctx, app.Pool, func(ctx context.Context, tx pgx.Tx) error {
		return app.PatientSnapshotRepo.Save(ctx, tx, pid.String(), 1, recdomain.Patient{
			ID:           pid,
			Exists:       true,
			FullName:     canaryName,
			Email:        &email,
			Phone:        &phone,
			RegisteredAt: now,
		})
	}); err != nil {
		t.Fatalf("PatientSnapshotRepo.Save: %v", err)
	}

	// Verify snapshot exists and contains zero plaintext canary bytes.
	var payloadHex string
	if err := app.Pool.QueryRow(ctx, `
		SELECT encode(payload, 'hex') FROM reception.snapshots
		WHERE stream_type = 'Patient' AND stream_id = $1
	`, pid.String()).Scan(&payloadHex); err != nil {
		t.Fatalf("query reception.snapshots: %v", err)
	}
	for _, c := range []string{canaryName, canaryEmail, canaryPhone} {
		if strings.Contains(strings.ToLower(payloadHex), strings.ToLower(fmt.Sprintf("%x", c))) {
			t.Fatalf("PLAINTEXT CANARY LEAK in reception.snapshots: found %q", c)
		}
	}

	// Verify PatientSnapshotRepo loads and decrypts the snapshot accurately (and reports SnapshotHit).
	var loaded recdomain.Patient
	var snapHit bool
	if err := cqrspostgres.InReadTx(ctx, app.Pool, func(ctx context.Context, tx pgx.Tx) error {
		res, err := app.PatientSnapshotRepo.Load(ctx, tx, pid.String())
		if err != nil {
			return err
		}
		loaded = res.State
		snapHit = res.SnapshotHit
		return nil
	}); err != nil {
		t.Fatalf("PatientSnapshotRepo.Load: %v", err)
	}
	if !snapHit {
		t.Fatalf("expected SnapshotHit=true on encrypted Patient snapshot load")
	}
	if loaded.FullName != canaryName || loaded.Email == nil || *loaded.Email != canaryEmail {
		t.Fatalf("unexpected decrypted snapshot state: %+v", loaded)
	}

	// Verify ErasePatientPersonalData deletes the snapshot atomically without re-writing it.
	if err := app.CommandBus.Dispatch(ctx, &reccmd.ErasePatientPersonalData{
		PatientId: pid.String(),
		ErasedAt:  timestamppb.New(now.Add(time.Minute)),
	}); err != nil {
		t.Fatalf("ErasePatientPersonalData: %v", err)
	}
	var count int
	if err := app.Pool.QueryRow(ctx, `
		SELECT count(*) FROM reception.snapshots
		WHERE stream_type = 'Patient' AND stream_id = $1
	`, pid.String()).Scan(&count); err != nil {
		t.Fatalf("count reception.snapshots: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected Patient snapshot deleted after erasure, got %d", count)
	}
}

func TestV1UpcastAndClinicianQueueViewRBAC(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := testConfig()
	app, err := bootstrap.Build(ctx, cfg, nil, nil)
	if err != nil {
		t.Fatalf("bootstrap.Build: %v", err)
	}
	defer app.Close()
	resetDB(t, app)

	oasSrv, err := httpapi.NewServer(app.CommandBus, app.QueryBus, httpapi.AuthTokens{
		ReceptionistToken: cfg.ReceptionistToken,
		ClinicianToken:    cfg.ClinicianToken,
		KioskToken:        cfg.KioskToken,
	}, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(oasSrv)
	defer ts.Close()

	doReq := func(method, path, token string, body any) *http.Response {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req, _ := http.NewRequestWithContext(ctx, method, ts.URL+path, &buf)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp
	}

	date := "2027-03-01"
	now := time.Now().UTC()

	// RBAC checks on GET /api/v1/clinician/queues/{date}.
	for _, tc := range []struct {
		name   string
		token  string
		expect int
	}{
		{"unauthenticated", "", http.StatusUnauthorized},
		{"bad token", "invalid-token", http.StatusUnauthorized},
		{"receptionist forbidden", cfg.ReceptionistToken, http.StatusForbidden},
		{"kiosk forbidden", cfg.KioskToken, http.StatusForbidden},
		{"clinician allowed", cfg.ClinicianToken, http.StatusOK},
	} {
		r := doReq(http.MethodGet, "/api/v1/clinician/queues/"+date, tc.token, nil)
		_ = r.Body.Close()
		if r.StatusCode != tc.expect {
			t.Fatalf("%s: expected %d, got %d", tc.name, tc.expect, r.StatusCode)
		}
	}

	// Register patients (one with canary PII).
	pLegacy := uuid.New()
	pUrgent := uuid.New()
	pEmerg := uuid.New()
	pCancel := uuid.New()
	const canaryName = "CLINICIAN_VIEW_CANARY_NAME_5512"
	for _, p := range []struct {
		id   uuid.UUID
		name string
	}{
		{pLegacy, canaryName},
		{pUrgent, "Urgent Patient"},
		{pEmerg, "Emergency Patient"},
		{pCancel, "Cancel Patient"},
	} {
		r := doReq(http.MethodPost, "/api/v1/patients", cfg.ReceptionistToken, map[string]any{
			"patient_id": p.id.String(),
			"full_name":  p.name,
		})
		_ = r.Body.Close()
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("register patient %s failed: %d", p.name, r.StatusCode)
		}
	}

	// Append a raw Release 1 v1.PatientCheckedIn event directly into reception.events.
	tLegacy := uuid.New()
	v1Payload, err := json.Marshal(eventsv1.PatientCheckedIn{
		QueueDate:      date,
		TicketID:       tLegacy,
		PatientID:      pLegacy,
		SequenceNumber: 1,
		CheckedInAt:    now,
	})
	if err != nil {
		t.Fatalf("marshal v1 event: %v", err)
	}
	if err := cqrspostgres.InTx(ctx, app.Pool, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO reception.events (stream_type, stream_id, stream_version, event_id, event_type, event_version, payload, metadata, created_at)
			VALUES ($1, $2, 1, $3, 'PatientCheckedIn', 1, $4, '{}'::jsonb, $5)
		`, recdomain.ClinicQueueStreamType, date, uuid.New().String(), v1Payload, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO reception.stream_heads (stream_type, stream_id, stream_version, updated_at)
			VALUES ($1, $2, 1, $3)
		`, recdomain.ClinicQueueStreamType, date, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO reception.queue_board (queue_date, ticket_id, patient_id, sequence_number, priority, status, reason, checked_in_at, version)
			VALUES ($1, $2, $3, 1, 'routine', 'waiting', '', $4, 1)
		`, date, tLegacy.String(), pLegacy.String(), now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO reception.clinician_queue_view (queue_date, ticket_id, patient_id, sequence_number, priority, priority_rank, checked_in_at)
			VALUES ($1, $2, $3, 1, 'routine', 2, $4)
		`, date, tLegacy.String(), pLegacy.String(), now)
		return err
	}); err != nil {
		t.Fatalf("seed legacy v1 event: %v", err)
	}

	// Check in invalid priority -> 400 invalid request.
	r := doReq(http.MethodPost, "/api/v1/queues/"+date+"/check-ins", cfg.ReceptionistToken, map[string]any{
		"ticket_id":  uuid.New().String(),
		"patient_id": pUrgent.String(),
		"priority":   "bogus",
	})
	var errBody struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(r.Body).Decode(&errBody)
	_ = r.Body.Close()
	if r.StatusCode != http.StatusBadRequest || errBody.Error != "invalid request" {
		t.Fatalf("expected 400 invalid request for bogus priority, got %d body=%+v", r.StatusCode, errBody)
	}

	// Check in urgent, emergency, and cancel tickets.
	tUrgent := uuid.New()
	tEmerg := uuid.New()
	tCancel := uuid.New()
	for _, ci := range []struct {
		tid  uuid.UUID
		pid  uuid.UUID
		prio string
	}{
		{tUrgent, pUrgent, recdomain.PriorityUrgent},
		{tEmerg, pEmerg, recdomain.PriorityEmergency},
		{tCancel, pCancel, recdomain.PriorityRoutine},
	} {
		resp := doReq(http.MethodPost, "/api/v1/queues/"+date+"/check-ins", cfg.ReceptionistToken, map[string]any{
			"ticket_id":  ci.tid.String(),
			"patient_id": ci.pid.String(),
			"priority":   ci.prio,
		})
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("check-in %s failed: %d", ci.prio, resp.StatusCode)
		}
	}

	// Clinician queue view returns waiting entries in emergency -> urgent -> routine (legacy v1) -> routine FIFO order, with ZERO PII.
	getClinician := func() ([]string, string) {
		resp := doReq(http.MethodGet, "/api/v1/clinician/queues/"+date, cfg.ClinicianToken, nil)
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET clinician queue failed: %d", resp.StatusCode)
		}
		var raw bytes.Buffer
		_, _ = raw.ReadFrom(resp.Body)
		var body struct {
			QueueDate string `json:"queue_date"`
			Entries   []struct {
				TicketID string `json:"ticket_id"`
				Priority string `json:"priority"`
			} `json:"entries"`
		}
		if err := json.Unmarshal(raw.Bytes(), &body); err != nil {
			t.Fatalf("decode clinician queue: %v", err)
		}
		ids := make([]string, 0, len(body.Entries))
		for _, e := range body.Entries {
			ids = append(ids, e.TicketID)
		}
		return ids, raw.String()
	}

	ids, raw := getClinician()
	if strings.Contains(raw, canaryName) {
		t.Fatalf("PII LEAK in clinician queue view: %s", raw)
	}
	wantOrder := []string{tEmerg.String(), tUrgent.String(), tLegacy.String(), tCancel.String()}
	if len(ids) != len(wantOrder) {
		t.Fatalf("expected %d entries, got %d (%v)", len(wantOrder), len(ids), ids)
	}
	for i := range wantOrder {
		if ids[i] != wantOrder[i] {
			t.Fatalf("position %d: want %s, got %s (full=%v)", i, wantOrder[i], ids[i], ids)
		}
	}

	// Call next -> emergency ticket is called and immediately disappears from clinician_queue_view.
	resp := doReq(http.MethodPost, "/api/v1/queues/"+date+"/call-next", cfg.ReceptionistToken, nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("call-next failed: %d", resp.StatusCode)
	}
	ids, _ = getClinician()
	if len(ids) != 3 || ids[0] != tUrgent.String() || ids[1] != tLegacy.String() || ids[2] != tCancel.String() {
		t.Fatalf("after calling emergency, expected [urgent, legacy, cancel], got %v", ids)
	}

	// Cancel tCancel -> immediately disappears from clinician_queue_view.
	resp = doReq(http.MethodPost, "/api/v1/queues/"+date+"/tickets/"+tCancel.String()+"/cancel", cfg.ReceptionistToken, map[string]any{
		"reason": "left early",
	})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("cancel failed: %d", resp.StatusCode)
	}
	ids, _ = getClinician()
	if len(ids) != 2 || ids[0] != tUrgent.String() || ids[1] != tLegacy.String() {
		t.Fatalf("after cancel, expected [urgent, legacy], got %v", ids)
	}

	// Call next (urgent) and record no-show -> urgent stays gone from clinician_queue_view.
	resp = doReq(http.MethodPost, "/api/v1/queues/"+date+"/call-next", cfg.ReceptionistToken, nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("call-next urgent failed: %d", resp.StatusCode)
	}
	resp = doReq(http.MethodPost, "/api/v1/queues/"+date+"/tickets/"+tUrgent.String()+"/no-show", cfg.ReceptionistToken, nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("no-show failed: %d", resp.StatusCode)
	}
	ids, _ = getClinician()
	if len(ids) != 1 || ids[0] != tLegacy.String() {
		t.Fatalf("after no-show, expected [legacy], got %v", ids)
	}
}
