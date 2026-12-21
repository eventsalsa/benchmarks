//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"eventsalsa.dev/choreo"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/bootstrap"
)

var (
	testPool    *pgxpool.Pool
	testConfig  bootstrap.Config
	testApp     *bootstrap.App
	testRec     *choreo.Recorder
	testServer  *httptest.Server
	testClient  *http.Client
	occBarrier  = newAppendBarrier()
	occIDPrefix = "occ-"
)

type appendBarrier struct {
	mu      sync.Mutex
	waiters map[string]int
	release map[string]chan struct{}
}

func newAppendBarrier() *appendBarrier {
	return &appendBarrier{
		waiters: make(map[string]int),
		release: make(map[string]chan struct{}),
	}
}

func (b *appendBarrier) wait(ctx context.Context, streamID string) error {
	b.mu.Lock()
	ch, ok := b.release[streamID]
	if !ok {
		ch = make(chan struct{})
		b.release[streamID] = ch
	}
	b.waiters[streamID]++
	if b.waiters[streamID] == 2 {
		close(ch)
	}
	b.mu.Unlock()
	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

const (
	flowHeader      = "X-Choreo-Flow"
	metaFlowKey     = "choreo_flow_key"
	metaTraceID     = "choreo_trace_id"
	metaTraceParent = "choreo_trace_parent"
)

var idSequence atomic.Int64

func newID(prefix string) string {
	return fmt.Sprintf("%s-%d-%s", prefix, idSequence.Add(1), uuid.New().String()[:8])
}

func TestMain(m *testing.M) {
	os.Exit(runMain(m))
}

func runMain(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	dsn, cleanupPostgres, err := startTestPostgres(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres: %v\n", err)
		return 1
	}
	defer cleanupPostgres()
	testConfig = bootstrap.Config{
		DatabaseURL:           dsn,
		AuthHMACSecret:        []byte("clinic-queue-integration-auth-secret"),
		PhoneBlindIndexSecret: []byte("clinic-queue-integration-blind-index-secret"),
		KEKID:                 "kek/local",
		KEKKey:                bytes.Repeat([]byte{0x42}, 32),
		PoolMaxConns:          40,
	}
	testPool, err = bootstrap.OpenPool(ctx, testConfig)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open pool: %v\n", err)
		return 1
	}
	if err := bootstrap.ApplyMigrations(ctx, testPool); err != nil {
		fmt.Fprintf(os.Stderr, "apply migrations: %v\n", err)
		return 1
	}

	testRec = choreo.NewRecorder()
	testApp, err = bootstrap.New(context.Background(), testPool, testConfig, traceOptions(testRec)...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap app: %v\n", err)
		return 1
	}
	testClient = &http.Client{Timeout: 15 * time.Second}
	testServer = httptest.NewServer(flowKeyHandler(testApp.Handler))

	code := m.Run()

	testServer.Close()
	testApp.Stop()
	testPool.Close()

	if tracePath := strings.TrimSpace(os.Getenv("CHOREO_TRACE_OUT")); tracePath != "" {
		if writeErr := testRec.WriteSnapshotOrRaw(tracePath); writeErr != nil {
			fmt.Fprintf(os.Stderr, "export choreo trace: %v\n", writeErr)
			if code == 0 {
				code = 1
			}
		}
	}
	return code
}

func startTestPostgres(ctx context.Context) (string, func(), error) {
	if dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")); dsn != "" {
		return dsn, func() {}, nil
	}
	container, err := postgres.Run(ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("clinic_queue_integration"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		return "", func() {}, fmt.Errorf("start postgres container: %w", err)
	}
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = container.Terminate(context.Background())
		return "", func() {}, fmt.Errorf("postgres connection string: %w", err)
	}
	cleanup := func() {
		if termErr := container.Terminate(context.Background()); termErr != nil {
			fmt.Fprintf(os.Stderr, "terminate postgres container: %v\n", termErr)
		}
	}
	return dsn, cleanup, nil
}

func flowKeyHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if flowKey := strings.TrimSpace(r.Header.Get(flowHeader)); flowKey != "" {
			r = r.WithContext(choreo.WithFlowKey(r.Context(), flowKey))
		}
		next.ServeHTTP(w, r)
	})
}
