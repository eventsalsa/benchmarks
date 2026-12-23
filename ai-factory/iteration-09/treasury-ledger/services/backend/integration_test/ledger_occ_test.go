//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/command"

	"example.com/treasury-ledger/internal/bootstrap"
	ledgercommands "example.com/treasury-ledger/internal/component/ledger/public/commands/v1"
)

func TestLedgerCommandHandlerOptimisticConcurrencyRetry(t *testing.T) {
	var arrived atomic.Int32
	var releaseOnce sync.Once
	release := make(chan struct{})
	env := startTestEnv(t, func(hooks *bootstrap.Hooks, _ *bootstrap.Config) {
		hooks.CommandMiddlewares = append(hooks.CommandMiddlewares, func(next command.UntypedFunc) command.UntypedFunc {
			return func(ctx context.Context, cmd any) error {
				if _, ok := cmd.(ledgercommands.PostSettlement); ok {
					if arrived.Add(1) == 2 {
						releaseOnce.Do(func() { close(release) })
					}
					select {
					case <-release:
					case <-ctx.Done():
						return ctx.Err()
					}
				}
				return next(ctx, cmd)
			}
		})
	})

	status, created, body := env.createTransfer(customerAToken, 4100)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	settledAt := time.Now().UTC().Truncate(time.Second)
	cmd := ledgercommands.PostSettlement{
		TransferID:      created.TransferID,
		DebitAccountID:  "customer_funds:" + customerAID,
		CreditAccountID: "settlement_clearing:USD",
		AmountMinor:     4100,
		Currency:        "USD",
		SettledAt:       settledAt,
		PostedAt:        settledAt,
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errCh <- env.app.Commands().Dispatch(env.ctx, cmd)
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent PostSettlement dispatch error: %v", err)
		}
	}

	var ledgerEvents, postings, snapshots int
	if err := env.pool.QueryRow(env.ctx, `
		SELECT (SELECT COUNT(*) FROM ledger.events WHERE stream_id = $1),
		       (SELECT COUNT(*) FROM ledger.ledger_postings WHERE transfer_id = $1),
		       (SELECT COUNT(*) FROM ledger.snapshots WHERE stream_id = $1)
	`, created.TransferID).Scan(&ledgerEvents, &postings, &snapshots); err != nil {
		t.Fatalf("count ledger state after concurrent commands: %v", err)
	}
	if ledgerEvents != 1 || postings != 1 || snapshots != 1 {
		t.Fatalf("concurrent command ledger state events=%d postings=%d snapshots=%d, want 1/1/1", ledgerEvents, postings, snapshots)
	}
	var debitTotal, creditTotal, balance int64
	if err := env.pool.QueryRow(env.ctx, `
		SELECT debit_total_minor, credit_total_minor, balance_minor
		FROM ledger.account_balances
		WHERE account_id = $1 AND currency = 'USD'
	`, "customer_funds:"+customerAID).Scan(&debitTotal, &creditTotal, &balance); err != nil {
		t.Fatalf("select debit balance after concurrent commands: %v", err)
	}
	if debitTotal != 4100 || creditTotal != 0 || balance != 4100 {
		t.Fatalf("debit balance after concurrent commands = %d/%d/%d, want 4100/0/4100", debitTotal, creditTotal, balance)
	}
}
