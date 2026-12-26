//go:build integration

package integration_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"library-loans/internal/bootstrap"
	"library-loans/internal/lending/domain"
	"library-loans/internal/lending/public/commands"
)

var (
	testPool  *pgxpool.Pool
	testApp   *bootstrap.LendingApp
	tracedApp *bootstrap.LendingApp
	testRec   *choreo.Recorder
)

type actorCtxKey struct{}

func withActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorCtxKey{}, actor)
}

func actorFromCtx(ctx context.Context) string {
	if v, ok := ctx.Value(actorCtxKey{}).(string); ok {
		return v
	}
	return ""
}

func commandName(cmd any) string {
	switch cmd.(type) {
	case commands.RegisterPatronV1:
		return "RegisterPatron"
	case commands.UpdatePatronContactV1:
		return "UpdatePatronContact"
	case commands.ErasePatronV1:
		return "ErasePatron"
	case commands.LiftPatronSuspensionV1:
		return "LiftPatronSuspension"
	case domain.SuspendPatron:
		return "SuspendPatron"
	case commands.RegisterCopyV1:
		return "RegisterCopy"
	case commands.OpenLoanV1:
		return "OpenLoan"
	case commands.ReturnLoanV1:
		return "ReturnLoan"
	case commands.PayLateFeeV1:
		return "PayLateFee"
	case domain.MarkCopyBorrowed:
		return "MarkCopyBorrowed"
	case domain.RestockCopy:
		return "RestockCopy"
	case domain.QuarantineCopy:
		return "QuarantineCopy"
	case domain.AssessLateFee:
		return "AssessLateFee"
	case domain.RecordAuditEntry:
		return "RecordAuditEntry"
	default:
		t := fmt.Sprintf("%T", cmd)
		if idx := strings.LastIndex(t, "."); idx >= 0 {
			return t[idx+1:]
		}
		return t
	}
}

func TestMain(m *testing.M) {
	ctx := context.Background()
	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("lending_test"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		log.Fatalf("start postgres container: %v", err)
	}
	defer func() {
		_ = pgContainer.Terminate(context.Background())
	}()

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Fatalf("get postgres connection string: %v", err)
	}

	testPool, err = bootstrap.NewPool(ctx, connStr, 20)
	if err != nil {
		log.Fatalf("create pool: %v", err)
	}
	defer testPool.Close()

	if err := bootstrap.ApplyMigrations(ctx, testPool); err != nil {
		log.Fatalf("apply migrations: %v", err)
	}

	kekKey := make([]byte, 32)
	if _, err := rand.Read(kekKey); err != nil {
		log.Fatalf("generate kek: %v", err)
	}
	hmacSecret := make([]byte, 32)
	if _, err := rand.Read(hmacSecret); err != nil {
		log.Fatalf("generate hmac secret: %v", err)
	}
	crypto, err := bootstrap.NewCrypto("test-kek-v1", kekKey, hmacSecret)
	if err != nil {
		log.Fatalf("init crypto: %v", err)
	}

	var errRec error
	testRec, errRec = choreo.NewRecorder()
	if errRec != nil {
		log.Fatalf("create choreo recorder: %v", errRec)
	}
	cmdTraceMW, err := trace.CommandMiddleware(
		testRec,
		"lending",
		trace.WithActorExtractor(actorFromCtx),
		trace.WithCommandNamer(commandName),
	)
	if err != nil {
		log.Fatalf("create command trace middleware: %v", err)
	}

	testApp, err = bootstrap.BuildLendingApp(testPool, crypto, watermill.NopLogger{})
	if err != nil {
		log.Fatalf("build untraced app: %v", err)
	}
	tracedApp, err = bootstrap.BuildLendingApp(testPool, crypto, watermill.NopLogger{}, cmdTraceMW)
	if err != nil {
		log.Fatalf("build traced app: %v", err)
	}

	code := m.Run()
	if outPath := os.Getenv("CHOREO_TRACE_OUT"); outPath != "" {
		if err := testRec.WriteSnapshot(outPath); err != nil {
			log.Printf("write choreo trace to %s: %v", outPath, err)
			code = 1
		}
	}
	os.Exit(code)
}

func resetDB(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stmts := []string{
		`TRUNCATE TABLE outbox_offsets, outbox_messages, audit_entries, late_fees, loans, copies, patrons, infrastructure.encryption_keys, infrastructure.encryption_keys_tombstones CASCADE`,
		`INSERT INTO outbox_offsets (consumer_group, offset_acked, last_processed_transaction_id) VALUES ('lending.outbox_forwarder', 0, '0') ON CONFLICT (consumer_group) DO NOTHING`,
	}
	for _, s := range stmts {
		if _, err := testPool.Exec(ctx, s); err != nil {
			t.Fatalf("resetDB failed on %q: %v", s, err)
		}
	}
	testApp.Crypto.Keyring.Invalidate()
}

func newTestID(prefix string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s-%x", prefix, b)
}
