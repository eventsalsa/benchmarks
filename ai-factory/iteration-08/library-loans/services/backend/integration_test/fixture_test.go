//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/cqrs/command"

	"example.com/library-loans/services/backend/internal/bootstrap"
	lendingmessaging "example.com/library-loans/services/backend/internal/component/lending/infra/messaging"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	deliveryhttp "example.com/library-loans/services/backend/internal/delivery/http"
)

const (
	librarianToken = bootstrap.DefaultLibrarianToken
	patronAToken   = bootstrap.DefaultPatronAToken
	patronBToken   = bootstrap.DefaultPatronBToken
	patronAID      = bootstrap.DefaultPatronASubjectID
	patronBID      = bootstrap.DefaultPatronBSubjectID
	httpTimeout    = 15 * time.Second
)

var (
	testApp      *bootstrap.App
	testServer   *httptest.Server
	testRec      *choreo.Recorder
	testCoord    *traceCoordinator
	testClient   = &http.Client{Timeout: httpTimeout}
	testPoisonCh <-chan *message.Message
)

func TestMain(m *testing.M) {
	os.Exit(runIntegrationMain(m))
}

func runIntegrationMain(m *testing.M) int {
	ctx := context.Background()
	container, err := postgres.Run(
		ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("lending"),
		postgres.WithUsername("lending"),
		postgres.WithPassword("lending"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		return 1
	}
	defer func() {
		if termErr := container.Terminate(context.Background()); termErr != nil {
			fmt.Fprintf(os.Stderr, "terminate postgres container: %v\n", termErr)
		}
	}()

	connString, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres connection string: %v\n", err)
		return 1
	}
	cfg := bootstrap.DefaultConfig()
	cfg.DatabaseURL = connString
	cfg.ForwarderPollInterval = 50 * time.Millisecond
	cfg.DBMaxConns = 20

	testRec = choreo.NewRecorder()
	testCoord = newTraceCoordinator(testRec)

	app, err := bootstrap.NewApp(ctx, cfg, bootstrap.Options{
		CommandMiddlewares: []command.Middleware{
			newTraceCommandMiddleware(testRec, testCoord),
		},
		ConsumerMiddlewares: []message.HandlerMiddleware{
			newTraceConsumerMiddleware(testRec, testCoord),
		},
		CopyEffects: []persistence.CopyEventEffect{
			newTraceCopyEffect(),
		},
		LateFeeEffects: []persistence.LateFeeEventEffect{
			newTraceLateFeeEffect(),
		},
		OutboxWriterDecorator: decorateTraceOutboxWriter(testCoord),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "create app: %v\n", err)
		return 1
	}
	if err := app.Start(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "start app: %v\n", err)
		_ = app.Close()
		return 1
	}
	testApp = app

	poisonCtx, poisonCancel := context.WithCancel(ctx)
	defer poisonCancel()
	poisonCh, err := app.Broker.Subscribe(poisonCtx, lendingmessaging.PoisonTopic)
	if err != nil {
		fmt.Fprintf(os.Stderr, "subscribe poison topic: %v\n", err)
		_ = app.Close()
		return 1
	}
	testPoisonCh = poisonCh

	tokens := make(map[string]deliveryhttp.TokenPrincipal, len(cfg.AuthTokens))
	for token, entry := range cfg.AuthTokens {
		tokens[token] = deliveryhttp.TokenPrincipal{Role: entry.Role, SubjectID: entry.SubjectID}
	}
	handler, err := deliveryhttp.NewServer(app.CommandBus, app.QueryBus, tokens, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create http server: %v\n", err)
		_ = app.Close()
		return 1
	}
	testServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if flowKey := strings.TrimSpace(r.Header.Get(traceFlowKeyHeader)); flowKey != "" {
			r = r.WithContext(choreo.WithFlowKey(r.Context(), flowKey))
		}
		handler.ServeHTTP(w, r)
	}))

	code := m.Run()
	if out := strings.TrimSpace(os.Getenv("CHOREO_TRACE_OUT")); out != "" {
		if writeErr := testRec.WriteSnapshotOrRaw(out); writeErr != nil {
			fmt.Fprintf(os.Stderr, "write choreo trace %q: %v\n", out, writeErr)
			if code == 0 {
				code = 1
			}
		}
	}

	testServer.Close()
	if closeErr := app.Close(); closeErr != nil {
		fmt.Fprintf(os.Stderr, "close app: %v\n", closeErr)
		if code == 0 {
			code = 1
		}
	}
	return code
}

func resetDB(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	statements := []string{
		`TRUNCATE TABLE outbox_offsets`,
		`INSERT INTO outbox_offsets (consumer_group, offset_acked, last_processed_transaction_id)
		 VALUES ('lending.outbox_forwarder', 0, '0')
		 ON CONFLICT (consumer_group) DO UPDATE
		 SET offset_acked = 0, last_processed_transaction_id = '0'`,
		`TRUNCATE TABLE outbox_messages`,
		`TRUNCATE TABLE lending_copies, catalog_entries, lending_late_fees, late_fee_ledger,
		 reservations, patron_late_fee_summaries,
		 infrastructure.encryption_keys, infrastructure.encryption_keys_tombstones`,
	}
	if err := pgx.BeginFunc(ctx, testApp.Pool, func(tx pgx.Tx) error {
		for _, stmt := range statements {
			if _, execErr := tx.Exec(ctx, stmt); execErr != nil {
				return fmt.Errorf("resetDB exec %q: %w", stmt, execErr)
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("%v", err)
	}
	testApp.InvalidateKeyCache()
	testCoord.reset()
}

type registerCopyBody struct {
	CopyID            string `json:"copyId"`
	ISBN              string `json:"isbn"`
	Title             string `json:"title"`
	DailyLateFeeCents int64  `json:"dailyLateFeeCents"`
	MaxLoanDays       int64  `json:"maxLoanDays"`
}

type checkoutCopyBody struct {
	CheckoutRef  string     `json:"checkoutRef"`
	CheckedOutAt *time.Time `json:"checkedOutAt,omitempty"`
}

type returnCopyBody struct {
	ReturnRef  string     `json:"returnRef"`
	ReturnedAt *time.Time `json:"returnedAt,omitempty"`
}

type catalogEntryBody struct {
	CopyID            string     `json:"copyId"`
	ISBN              string     `json:"isbn"`
	Title             string     `json:"title"`
	DailyLateFeeCents int64      `json:"dailyLateFeeCents"`
	MaxLoanDays       int64      `json:"maxLoanDays"`
	Status            string     `json:"status"`
	BorrowerPatronID  string     `json:"borrowerPatronId,omitempty"`
	DueAt             *time.Time `json:"dueAt,omitempty"`
}

type listCatalogBody struct {
	Entries []catalogEntryBody `json:"entries"`
}

type lateFeeBody struct {
	FeeID       string    `json:"feeId"`
	CopyID      string    `json:"copyId"`
	PatronID    string    `json:"patronId"`
	ReturnRef   string    `json:"returnRef"`
	DaysLate    int64     `json:"daysLate"`
	AmountCents int64     `json:"amountCents"`
	AssessedAt  time.Time `json:"assessedAt"`
}

type listLateFeesBody struct {
	Fees []lateFeeBody `json:"fees"`
}

type reserveCopyBody struct {
	ReservationID string     `json:"reservationId"`
	ReservedAt    *time.Time `json:"reservedAt,omitempty"`
}

type reservationBody struct {
	ReservationID string    `json:"reservationId"`
	CopyID        string    `json:"copyId"`
	PatronID      string    `json:"patronId"`
	Status        string    `json:"status"`
	QueuePosition int64     `json:"queuePosition"`
	ReservedAt    time.Time `json:"reservedAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type listReservationsBody struct {
	Reservations []reservationBody `json:"reservations"`
}

type patronLateFeeSummaryBody struct {
	PatronID         string     `json:"patronId"`
	FeeCount         int64      `json:"feeCount"`
	TotalAmountCents int64      `json:"totalAmountCents"`
	LastAssessedAt   *time.Time `json:"lastAssessedAt,omitempty"`
}

type problemBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func requestAPI(
	t *testing.T,
	method string,
	path string,
	token string,
	flowKey string,
	body any,
) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body for %s %s: %v", method, path, err)
		}
		reader = bytes.NewReader(payload)
	}
	ctx, cancel := context.WithTimeout(context.Background(), httpTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, testServer.URL+path, reader)
	if err != nil {
		t.Fatalf("create request %s %s: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if flowKey != "" {
		req.Header.Set(traceFlowKeyHeader, flowKey)
	}
	resp, err := testClient.Do(req)
	if err != nil {
		t.Fatalf("execute request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response %s %s: %v", method, path, err)
	}
	return resp.StatusCode, raw
}

func decodeJSON[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode JSON %s: %v", string(raw), err)
	}
	return out
}

func expectStatus(t *testing.T, method, path string, got, want int, raw []byte) {
	t.Helper()
	if got != want {
		t.Fatalf("%s %s: status = %d, want %d, body = %s", method, path, got, want, string(raw))
	}
}

func expectProblem(t *testing.T, raw []byte, wantStatus int, gotStatus int, wantCode string) {
	t.Helper()
	expectStatus(t, "response", "", gotStatus, wantStatus, raw)
	problem := decodeJSON[problemBody](t, raw)
	if problem.Code != wantCode {
		t.Fatalf("problem code = %q, want %q, body = %s", problem.Code, wantCode, string(raw))
	}
	if strings.TrimSpace(problem.Message) == "" {
		t.Fatalf("problem message is empty, body = %s", string(raw))
	}
}

func registerCopyBodyFor(copyID, isbn, title string, dailyFee, maxDays int64) registerCopyBody {
	return registerCopyBody{
		CopyID:            copyID,
		ISBN:              isbn,
		Title:             title,
		DailyLateFeeCents: dailyFee,
		MaxLoanDays:       maxDays,
	}
}

func doRegisterCopy(t *testing.T, token, flowKey string, body registerCopyBody) (int, []byte) {
	t.Helper()
	return requestAPI(t, http.MethodPost, "/v1/copies", token, flowKey, body)
}

func doCheckoutCopy(t *testing.T, token, flowKey, copyID string, body checkoutCopyBody) (int, []byte) {
	t.Helper()
	return requestAPI(t, http.MethodPost, "/v1/copies/"+copyID+"/checkouts", token, flowKey, body)
}

func doReturnCopy(t *testing.T, token, flowKey, copyID string, body returnCopyBody) (int, []byte) {
	t.Helper()
	return requestAPI(t, http.MethodPost, "/v1/copies/"+copyID+"/returns", token, flowKey, body)
}

func doGetCatalogEntry(t *testing.T, token, copyID string) (int, []byte) {
	t.Helper()
	return requestAPI(t, http.MethodGet, "/v1/copies/"+copyID, token, "", nil)
}

func doListCatalog(t *testing.T, token string) (int, []byte) {
	t.Helper()
	return requestAPI(t, http.MethodGet, "/v1/copies", token, "", nil)
}

func doListLateFees(t *testing.T, token string) (int, []byte) {
	t.Helper()
	return requestAPI(t, http.MethodGet, "/v1/late-fees", token, "", nil)
}

func doGetLateFee(t *testing.T, token, feeID string) (int, []byte) {
	t.Helper()
	return requestAPI(t, http.MethodGet, "/v1/late-fees/"+feeID, token, "", nil)
}

func doReserveCopy(t *testing.T, token, flowKey, copyID string, body reserveCopyBody) (int, []byte) {
	t.Helper()
	return requestAPI(t, http.MethodPost, "/v1/copies/"+copyID+"/reservations", token, flowKey, body)
}

func doCancelReservation(t *testing.T, token, flowKey, copyID, reservationID string) (int, []byte) {
	t.Helper()
	return requestAPI(t, http.MethodDelete, "/v1/copies/"+copyID+"/reservations/"+reservationID, token, flowKey, nil)
}

func doListReservations(t *testing.T, token, copyID string) (int, []byte) {
	t.Helper()
	return requestAPI(t, http.MethodGet, "/v1/copies/"+copyID+"/reservations", token, "", nil)
}

func doGetPatronLateFeeSummary(t *testing.T, token, patronID string) (int, []byte) {
	t.Helper()
	return requestAPI(t, http.MethodGet, "/v1/patrons/"+patronID+"/late-fee-summary", token, "", nil)
}

func mustRegisterCopy(t *testing.T, copyID, isbn, title string, dailyFee, maxDays int64) catalogEntryBody {
	t.Helper()
	body := registerCopyBodyFor(copyID, isbn, title, dailyFee, maxDays)
	status, raw := doRegisterCopy(t, librarianToken, "", body)
	expectStatus(t, http.MethodPost, "/v1/copies", status, http.StatusCreated, raw)
	return decodeJSON[catalogEntryBody](t, raw)
}

func mustCheckoutCopy(t *testing.T, copyID, token, checkoutRef string, checkedOutAt time.Time) catalogEntryBody {
	t.Helper()
	at := checkedOutAt.UTC()
	status, raw := doCheckoutCopy(t, token, "", copyID, checkoutCopyBody{
		CheckoutRef:  checkoutRef,
		CheckedOutAt: &at,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/checkouts", status, http.StatusOK, raw)
	return decodeJSON[catalogEntryBody](t, raw)
}

func mustReturnCopy(t *testing.T, copyID, token, returnRef string, returnedAt time.Time) catalogEntryBody {
	t.Helper()
	at := returnedAt.UTC()
	status, raw := doReturnCopy(t, token, "", copyID, returnCopyBody{
		ReturnRef:  returnRef,
		ReturnedAt: &at,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/returns", status, http.StatusOK, raw)
	return decodeJSON[catalogEntryBody](t, raw)
}

func mustReserveCopy(t *testing.T, copyID, token, reservationID string, reservedAt time.Time) reservationBody {
	t.Helper()
	at := reservedAt.UTC()
	status, raw := doReserveCopy(t, token, "", copyID, reserveCopyBody{
		ReservationID: reservationID,
		ReservedAt:    &at,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/reservations", status, http.StatusCreated, raw)
	return decodeJSON[reservationBody](t, raw)
}

func mustCancelReservation(t *testing.T, copyID, token, reservationID string) reservationBody {
	t.Helper()
	status, raw := doCancelReservation(t, token, "", copyID, reservationID)
	expectStatus(t, http.MethodDelete, "/v1/copies/"+copyID+"/reservations/"+reservationID, status, http.StatusOK, raw)
	return decodeJSON[reservationBody](t, raw)
}

func waitForLateFees(t *testing.T, expected int) []lateFeeBody {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last []lateFeeBody
	for {
		status, raw := doListLateFees(t, librarianToken)
		if status == http.StatusOK {
			list := decodeJSON[listLateFeesBody](t, raw)
			last = list.Fees
			if len(last) >= expected {
				return last
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d late fee(s), saw %d, last status=%d body=%s", expected, len(last), status, string(raw))
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func copyVersion(t *testing.T, copyID string) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var version int64
	if err := testApp.Pool.QueryRow(ctx, `SELECT version FROM lending_copies WHERE copy_id = $1::uuid`, copyID).Scan(&version); err != nil {
		t.Fatalf("query copy version %s: %v", copyID, err)
	}
	return version
}

func newUUID() string {
	return uuid.New().String()
}

func encryptEntityForTest(
	t *testing.T,
	scope string,
	scopeID string,
	plaintext []byte,
	aad []byte,
) ([]byte, int) {
	t.Helper()
	var (
		ciphertext []byte
		keyVersion int
	)
	err := pgx.BeginFunc(context.Background(), testApp.Pool, func(tx pgx.Tx) error {
		var encErr error
		ciphertext, keyVersion, encErr = testApp.Crypto.EncryptEntity(
			context.Background(),
			tx,
			scope,
			scopeID,
			plaintext,
			aad,
		)
		return encErr
	})
	if err != nil {
		t.Fatalf("encrypt entity payload: %v", err)
	}
	return ciphertext, keyVersion
}
