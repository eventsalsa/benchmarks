//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"
)

const (
	journeyWait = 5 * time.Second
	ledgerWait  = 2 * time.Second
)

func waitForPayoutStatus(t *testing.T, payoutID, want string, timeout time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var status string
	var err error
	for {
		err = testPool.QueryRow(ctx,
			`SELECT status FROM payouts.payout_ledger WHERE payout_id = $1`, payoutID,
		).Scan(&status)
		if err == nil && status == want {
			return
		}
		if ctx.Err() != nil {
			t.Fatalf("payout %s ledger status = %q (err=%v), want %q", payoutID, status, err, want)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// waitForPayoutLifecycle waits for the payout event within the journey SLA, then
// for the async payout_ledger projection within its consistency SLA.
func waitForPayoutLifecycle(t *testing.T, payoutID, eventType, ledgerStatus string) int64 {
	t.Helper()
	position := waitForPayoutEvent(t, payoutID, eventType, journeyWait)
	waitForPayoutStatus(t, payoutID, ledgerStatus, ledgerWait)
	assertPayoutLedgerCheckpoint(t, payoutID, position)
	return position
}

func waitForPayoutEvent(t *testing.T, payoutID, eventType string, timeout time.Duration) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var position int64
	var err error
	for {
		err = testPool.QueryRow(ctx,
			`SELECT COALESCE(MAX(global_position), 0) FROM payouts.events
			 WHERE stream_id = $1 AND event_type = $2`, payoutID, eventType,
		).Scan(&position)
		if err == nil && position > 0 {
			return position
		}
		if ctx.Err() != nil {
			t.Fatalf("payout %s event %s = %d (err=%v), want a persisted event within %s",
				payoutID, eventType, position, err, timeout)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func assertPayoutLedgerCheckpoint(t *testing.T, payoutID string, eventPosition int64) {
	t.Helper()
	checkpoint := queryInt64(t,
		`SELECT last_position FROM payouts.consumer_checkpoints WHERE handler_name = $1`,
		payoutLedgerName)
	latest := queryInt64(t,
		`SELECT COALESCE(MAX(global_position), 0) FROM payouts.events WHERE stream_id = $1`,
		payoutID)
	if checkpoint < eventPosition || checkpoint < latest {
		t.Fatalf("payout_ledger checkpoint = %d, want >= event position %d and latest stream position %d",
			checkpoint, eventPosition, latest)
	}
}

func queryCount(t *testing.T, query string, args ...any) int {
	t.Helper()
	var count int
	if err := testPool.QueryRow(context.Background(), query, args...).Scan(&count); err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	return count
}

func queryInt64(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var value int64
	if err := testPool.QueryRow(context.Background(), query, args...).Scan(&value); err != nil {
		t.Fatalf("int64 query failed: %v", err)
	}
	return value
}

func queryString(t *testing.T, query string, args ...any) string {
	t.Helper()
	var value string
	if err := testPool.QueryRow(context.Background(), query, args...).Scan(&value); err != nil {
		t.Fatalf("string query failed: %v", err)
	}
	return value
}

func waitForCountAtLeast(
	t *testing.T,
	description, query string,
	minCount int,
	timeout time.Duration,
	args ...any,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	for {
		var count int
		err := testPool.QueryRow(ctx, query, args...).Scan(&count)
		if err == nil && count >= minCount {
			return
		}
		if ctx.Err() != nil {
			t.Fatalf("%s: count = %d (err=%v), want >= %d", description, count, err, minCount)
		}
		time.Sleep(25 * time.Millisecond)
	}
}
