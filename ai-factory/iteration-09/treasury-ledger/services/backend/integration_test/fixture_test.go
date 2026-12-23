//go:build integration

package integration_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"example.com/treasury-ledger/internal/bootstrap"
)

var (
	testDatabaseURL string
	testKEK         string
)

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)

	cleanup, err := provisionTestDatabase(ctx)
	if err != nil {
		cancel()
		fmt.Fprintf(os.Stderr, "provision test database: %v\n", err)
		os.Exit(1)
	}
	if err := prepareTestDatabase(ctx); err != nil {
		cancel()
		cleanup()
		fmt.Fprintf(os.Stderr, "prepare test database: %v\n", err)
		os.Exit(1)
	}

	code := m.Run()
	cancel()
	cleanup()
	os.Exit(code)
}

func prepareTestDatabase(ctx context.Context) error {
	pool, err := bootstrap.NewMigrationPool(ctx, testDatabaseURL)
	if err != nil {
		return fmt.Errorf("connect test database: %w", err)
	}
	if err := bootstrap.ApplyMigrations(ctx, pool); err != nil {
		pool.Close()
		return fmt.Errorf("apply migrations: %w", err)
	}
	pool.Close()

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return fmt.Errorf("generate KEK: %w", err)
	}
	testKEK = base64.StdEncoding.EncodeToString(key)
	return nil
}

// provisionTestDatabase starts the pinned testcontainers-go PostgreSQL container.
// When the container runtime is unavailable, TEST_DATABASE_ADMIN_URL explicitly opts into
// an isolated per-run database that is created from that admin connection and dropped after the run.
func provisionTestDatabase(ctx context.Context) (func(), error) {
	container, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("treasury"),
		postgres.WithUsername("treasury"),
		postgres.WithPassword("treasury"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(90*time.Second),
		),
	)
	if err == nil {
		testDatabaseURL, err = container.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			_ = container.Terminate(context.Background())
			return nil, fmt.Errorf("get container connection string: %w", err)
		}
		return func() { _ = container.Terminate(context.Background()) }, nil
	}

	adminURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_ADMIN_URL"))
	if adminURL == "" {
		return nil, fmt.Errorf("start testcontainers PostgreSQL (%w) and TEST_DATABASE_ADMIN_URL is not set", err)
	}
	fmt.Fprintf(os.Stderr, "testcontainers unavailable (%v); using an isolated database from TEST_DATABASE_ADMIN_URL\n", err)

	databaseName, err := isolatedTestDatabaseName()
	if err != nil {
		return nil, fmt.Errorf("generate isolated database name: %w", err)
	}
	adminConn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return nil, fmt.Errorf("connect PostgreSQL admin database: %w", err)
	}
	if _, err := adminConn.Exec(ctx, `CREATE DATABASE `+pgx.Identifier{databaseName}.Sanitize()); err != nil {
		_ = adminConn.Close(ctx)
		return nil, fmt.Errorf("create isolated test database: %w", err)
	}
	if err := adminConn.Close(ctx); err != nil {
		return nil, fmt.Errorf("close PostgreSQL admin connection: %w", err)
	}
	testDatabaseURL, err = databaseURLForName(adminURL, databaseName)
	if err != nil {
		return nil, err
	}
	return func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		conn, err := pgx.Connect(cleanupCtx, adminURL)
		if err != nil {
			fmt.Fprintf(os.Stderr, "cleanup isolated test database %s: %v\n", databaseName, err)
			return
		}
		defer func() { _ = conn.Close(cleanupCtx) }()
		if _, err := conn.Exec(cleanupCtx, `DROP DATABASE `+pgx.Identifier{databaseName}.Sanitize()+` WITH (FORCE)`); err != nil {
			fmt.Fprintf(os.Stderr, "drop isolated test database %s: %v\n", databaseName, err)
		}
	}, nil
}

func isolatedTestDatabaseName() (string, error) {
	random := make([]byte, 6)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return "treasury_test_" + hex.EncodeToString(random), nil
}

func databaseURLForName(adminURL, databaseName string) (string, error) {
	parsed, err := url.Parse(adminURL)
	if err != nil {
		return "", fmt.Errorf("parse admin database URL: %w", err)
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("admin database URL must include scheme and host")
	}
	parsed.Path = "/" + databaseName
	parsed.RawPath = ""
	return parsed.String(), nil
}

func resetDatabase(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	pool, err := bootstrap.NewPool(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect reset pool: %v", err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `
		TRUNCATE TABLE
			transfers.outbox_offsets, transfers.outbox_messages,
			messaging.offsets_transfers_integration_transfer_settled_v1,
			messaging.messages_transfers_integration_transfer_settled_v1,
			messaging.offsets_transfers_integration_transfer_settled_v2,
			messaging.messages_transfers_integration_transfer_settled_v2,
			messaging.offsets_transfers_notifications_settlement_requested_v1,
			messaging.messages_transfers_notifications_settlement_requested_v1,
			messaging.offsets_treasury_poison_v1,
			messaging.messages_treasury_poison_v1,
			transfers.events, transfers.stream_heads, transfers.snapshots,
			transfers.encryption_keys, transfers.encryption_keys_tombstones,
			transfers.transfer_summaries, transfers.consumer_poison,
			transfers.consumer_submission_instances, transfers.consumer_submission_assignments,
			transfers.consumer_submission_checkpoints, transfers.consumer_submission_leader_leases,
			transfers.consumer_settlement_instances, transfers.consumer_settlement_assignments,
			transfers.consumer_settlement_checkpoints, transfers.consumer_settlement_leader_leases,
			ledger.events, ledger.stream_heads, ledger.snapshots, ledger.ledger_postings, ledger.account_balances,
			compliance.events, compliance.stream_heads, compliance.snapshots, compliance.compliance_reviews
		RESTART IDENTITY CASCADE
	`)
	if err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO transfers.outbox_offsets (consumer_group, offset_acked, last_processed_transaction_id)
		VALUES ('transfers.outbox_forwarder', 0, '0')
		ON CONFLICT (consumer_group) DO NOTHING
	`)
	if err != nil {
		t.Fatalf("seed outbox offset: %v", err)
	}
}
