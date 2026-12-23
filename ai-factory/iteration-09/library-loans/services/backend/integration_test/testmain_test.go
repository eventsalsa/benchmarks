//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/choreo"
	"example.com/library-lending/backend/internal/bootstrap"
	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	testKEK        = "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE="
	testBlindIndex = "AgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgI="
)

var (
	testDatabaseURL string
	traceRecorder   *choreo.Recorder
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	dbURL, cleanup, err := provisionDatabase(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "provision database: %v\n", err)
		os.Exit(1)
	}
	testDatabaseURL = dbURL
	traceRecorder = choreo.NewRecorder()

	migratePool, err := bootstrap.NewPoolWithMaxConns(ctx, testDatabaseURL, 8)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create migration pool: %v\n", err)
		cleanup()
		os.Exit(1)
	}
	if err := bootstrap.RunMigrations(ctx, migratePool); err != nil {
		fmt.Fprintf(os.Stderr, "run migrations: %v\n", err)
		migratePool.Close()
		cleanup()
		os.Exit(1)
	}
	migratePool.Close()

	exitCode := m.Run()
	out := os.Getenv("CHOREO_TRACE_OUT")
	if out != "" || os.Getenv(choreo.EnvRawDir) != "" {
		if err := traceRecorder.WriteSnapshotOrRaw(out); err != nil {
			fmt.Fprintf(os.Stderr, "write choreo trace: %v\n", err)
			exitCode = 1
		}
	}
	cleanup()
	os.Exit(exitCode)
}

func provisionDatabase(ctx context.Context) (string, func(), error) {
	if override := strings.TrimSpace(os.Getenv("LENDING_TEST_DATABASE_URL")); override != "" {
		return provisionLocalDatabase(ctx, override)
	}
	return provisionContainerDatabase(ctx)
}

func provisionLocalDatabase(ctx context.Context, adminURL string) (string, func(), error) {
	parsed, err := url.Parse(adminURL)
	if err != nil || parsed.Scheme == "" {
		return "", nil, fmt.Errorf("LENDING_TEST_DATABASE_URL must be a postgres URL")
	}
	dbName := fmt.Sprintf("lending_it_%d", time.Now().UnixNano())
	adminConn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return "", nil, fmt.Errorf("connect admin database: %w", err)
	}
	if _, err := adminConn.Exec(ctx, `CREATE DATABASE "`+dbName+`"`); err != nil {
		_ = adminConn.Close(ctx)
		return "", nil, fmt.Errorf("create test database: %w", err)
	}
	_ = adminConn.Close(ctx)

	testURL := *parsed
	testURL.Path = "/" + dbName
	cleanup := func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		conn, err := pgx.Connect(cleanupCtx, adminURL)
		if err != nil {
			return
		}
		defer conn.Close(cleanupCtx)
		_, _ = conn.Exec(cleanupCtx, `DROP DATABASE IF EXISTS "`+dbName+`" WITH (FORCE)`)
	}
	return testURL.String(), cleanup, nil
}

func provisionContainerDatabase(ctx context.Context) (string, func(), error) {
	container, err := postgres.Run(
		ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("lending_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(90*time.Second),
		),
	)
	if err != nil {
		return "", nil, fmt.Errorf("start postgres container: %w", err)
	}
	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = testcontainers.TerminateContainer(container)
		return "", nil, fmt.Errorf("postgres container connection string: %w", err)
	}
	cleanup := func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = testcontainers.TerminateContainer(container, testcontainers.StopContext(cleanupCtx))
	}
	return connStr, cleanup, nil
}
