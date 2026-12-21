//go:build integration

package integration_test

import (
	"context"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"eventsalsa.dev/choreo"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/bootstrap"
)

const (
	testDatabase        = "treasury_ledger_test"
	testMaxPoolConns    = 16
	testIdleTxTimeout   = "10s"
	testContainerImage  = "postgres:17-alpine"
	testMainTimeout     = 120 * time.Second
	testResetTimeout    = 10 * time.Second
	testConsumerTimeout = 5 * time.Second
)

var (
	testPool *pgxpool.Pool
	recorder *choreo.Recorder
)

func TestMain(m *testing.M) {
	os.Exit(runTestMain(m))
}

func runTestMain(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), testMainTimeout)
	defer cancel()

	pgContainer, err := postgres.Run(ctx,
		testContainerImage,
		postgres.WithDatabase(testDatabase),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		log.Printf("integration_test: start postgres container: %v", err)
		return 1
	}
	defer func() {
		if termErr := pgContainer.Terminate(context.Background()); termErr != nil {
			log.Printf("integration_test: terminate postgres container: %v", termErr)
		}
	}()

	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Printf("integration_test: postgres dsn: %v", err)
		return 1
	}
	pool, err := newTestPool(ctx, dsn)
	if err != nil {
		log.Printf("integration_test: create pool: %v", err)
		return 1
	}
	defer pool.Close()

	if err := bootstrap.ApplyMigrations(ctx, pool); err != nil {
		log.Printf("integration_test: apply migrations: %v", err)
		return 1
	}

	testPool = pool
	recorder = choreo.NewRecorder()
	code := m.Run()
	if err := exportTrace(); err != nil {
		log.Printf("integration_test: export trace: %v", err)
		if code == 0 {
			code = 1
		}
	}
	return code
}

func newTestPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = testMaxPoolConns
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = testIdleTxTimeout
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func exportTrace() error {
	outPath := strings.TrimSpace(os.Getenv("CHOREO_TRACE_OUT"))
	if outPath == "" && strings.TrimSpace(os.Getenv(choreo.EnvRawDir)) == "" {
		return nil
	}
	return recorder.WriteSnapshotOrRaw(os.Getenv("CHOREO_TRACE_OUT"))
}

// resetDB truncates all tenant tables while preserving schemas, partitions, and indexes.
func resetDB(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testResetTimeout)
	defer cancel()
	stmts := []string{
		`TRUNCATE TABLE
			expenses.events, expenses.stream_heads, expenses.snapshots,
			expenses.consumer_instances, expenses.consumer_assignments,
			expenses.consumer_checkpoints, expenses.consumer_leader_leases,
			expenses.expense_summaries, expenses.consumer_dead_letters`,
		`ALTER SEQUENCE expenses.events_global_position_seq RESTART WITH 1`,
		`TRUNCATE TABLE
			payouts.events, payouts.stream_heads,
			payouts.consumer_instances, payouts.consumer_assignments,
			payouts.consumer_checkpoints, payouts.consumer_leader_leases,
			payouts.payout_ledger, payouts.consumer_dead_letters`,
		`ALTER SEQUENCE payouts.events_global_position_seq RESTART WITH 1`,
	}
	for _, stmt := range stmts {
		if _, err := testPool.Exec(ctx, stmt); err != nil {
			t.Fatalf("resetDB exec %q: %v", stmt, err)
		}
	}
}

// waitForConsumersStopped waits until every consumer daemon has unregistered its instance.
func waitForConsumersStopped(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testConsumerTimeout)
	defer cancel()
	query := `SELECT
		(SELECT count(*) FROM expenses.consumer_instances) +
		(SELECT count(*) FROM payouts.consumer_instances)`
	for {
		var count int
		if err := testPool.QueryRow(ctx, query).Scan(&count); err == nil && count == 0 {
			return
		}
		if ctx.Err() != nil {
			t.Logf("consumer daemons did not fully unregister within %s", testConsumerTimeout)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}
