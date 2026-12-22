//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"eventsalsa.dev/choreo"

	"treasury-ledger/backend/internal/bootstrap"
)

const (
	minTestPoolConns = 24

	testWebhookSecret = "treasury-bank-webhook-test-secret"
	testWebhookPath   = "/api/v1/webhooks/bank"

	flowHeader = "X-Choreo-Flow"

	tokenEmployee    = "test-token-employee"
	tokenManager     = "test-token-manager"
	tokenManagerEmp1 = "test-token-manager-emp-1"
	tokenFinanceOps  = "test-token-finance-ops"

	userEmp1 = "emp-1"
	userMgr1 = "mgr-1"
	userFin1 = "fin-1"
)

const (
	expensesConsumerInstancesTable   = "expenses.consumer_instances"
	expensesConsumerAssignmentsTable = "expenses.consumer_assignments"
	expensesConsumerCheckpointsTable = "expenses.consumer_checkpoints"
	expensesConsumerLeaderLeases     = "expenses.consumer_leader_leases"
	payoutsConsumerInstancesTable    = "payouts.consumer_instances"
	payoutsConsumerAssignmentsTable  = "payouts.consumer_assignments"
	payoutsConsumerCheckpointsTable  = "payouts.consumer_checkpoints"
	payoutsConsumerLeaderLeases      = "payouts.consumer_leader_leases"
	payoutReactorMaxRetries          = 3
)

var (
	testPool     *pgxpool.Pool
	testRecorder = choreo.NewRecorder()
)

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	postgresContainer, err := postgres.Run(
		ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("treasury_ledger"),
		postgres.WithUsername("treasury"),
		postgres.WithPassword("treasury"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		os.Exit(1)
	}

	code := runSuite(ctx, postgresContainer, m)
	if terminateErr := postgresContainer.Terminate(context.Background()); terminateErr != nil {
		fmt.Fprintf(os.Stderr, "terminate postgres container: %v\n", terminateErr)
	}
	os.Exit(code)
}

func runSuite(ctx context.Context, postgresContainer *postgres.PostgresContainer, m *testing.M) int {
	connStr, err := postgresContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres connection string: %v\n", err)
		return 1
	}

	poolCfg, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse postgres connection string: %v\n", err)
		return 1
	}
	poolCfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	if poolCfg.MaxConns < minTestPoolConns {
		poolCfg.MaxConns = minTestPoolConns
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open postgres pool: %v\n", err)
		return 1
	}
	testPool = pool

	if err := pool.Ping(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "ping postgres: %v\n", err)
		pool.Close()
		return 1
	}
	if err := bootstrap.RunMigrations(ctx, pool); err != nil {
		fmt.Fprintf(os.Stderr, "run migrations: %v\n", err)
		pool.Close()
		return 1
	}

	code := m.Run()
	exportChoreoTrace()
	pool.Close()
	return code
}

func exportChoreoTrace() {
	outPath := strings.TrimSpace(os.Getenv("CHOREO_TRACE_OUT"))
	rawDir := strings.TrimSpace(os.Getenv(choreo.EnvRawDir))
	if outPath == "" && rawDir == "" {
		return
	}
	if err := testRecorder.WriteSnapshotOrRaw(outPath); err != nil {
		fmt.Fprintf(os.Stderr, "export choreo trace: %v\n", err)
	}
}

func resetDB(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Truncate the offsets table before the outbox messages table to avoid
	// lock-order deadlocks with the forwarder, then restore the zero offset.
	statements := []string{
		`TRUNCATE TABLE public.outbox_offsets`,
		`TRUNCATE TABLE public.outbox_messages`,
		`INSERT INTO public.outbox_offsets (consumer_group, offset_acked, last_processed_transaction_id)
		 VALUES ('payouts.outbox_forwarder', 0, '0')`,
		`TRUNCATE TABLE
			expenses.consumer_leader_leases,
			expenses.consumer_assignments,
			expenses.consumer_checkpoints,
			expenses.consumer_instances,
			expenses.expense_summaries,
			expenses.snapshots,
			expenses.stream_heads,
			expenses.events
		 RESTART IDENTITY`,
		`TRUNCATE TABLE
			payouts.consumer_leader_leases,
			payouts.consumer_assignments,
			payouts.consumer_checkpoints,
			payouts.consumer_instances,
			payouts.payout_ledger,
			payouts.snapshots,
			payouts.stream_heads,
			payouts.events
		 RESTART IDENTITY`,
	}
	for _, stmt := range statements {
		if _, err := testPool.Exec(ctx, stmt); err != nil {
			t.Fatalf("reset db statement %q: %v", stmt, err)
		}
	}
}
