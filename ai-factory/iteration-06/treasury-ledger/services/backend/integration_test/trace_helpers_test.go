//go:build integration

package integration_test

import (
	"context"
	"net/http"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/bootstrap"
	expensespublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public"
	expensescommands "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/commands"
	payoutspublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public"
	payoutscommands "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public/commands"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/delivery/http/rest"
)

const (
	expensesBC               = "expenses"
	payoutsBC                = "payouts"
	bankPayoutGatewayName    = "BankPayoutGateway"
	choreoTraceStateHeader   = "x-choreo-trace-state"
	expenseSummariesRead     = "expenses.expense_summaries"
	payoutLedgerRead         = "payouts.payout_ledger"
	expenseSummariesName     = "expense_summaries"
	payoutLedgerName         = "payout_ledger"
	projectionUpsertOp       = "upsert"
	expenseApprovedContract  = expensespublic.ExpenseApprovedV1Contract
	expenseApprovedEventName = expensespublic.ExpenseApprovedV1DisplayName
)

// traceHooks wires bootstrap Hooks with choreo/trace decorators; nil rec disables tracing.
func traceHooks(rec *choreo.Recorder) bootstrap.Hooks {
	if rec == nil {
		return bootstrap.Hooks{}
	}
	return bootstrap.Hooks{
		CommandMiddleware: trace.RoutedCommandMiddleware(rec, resolveCommandBC,
			trace.WithActorExtractor(func(ctx context.Context) string {
				return rest.ActorRoleFromContext(ctx)
			}),
		),
		WrapExpensesEventStore: func(es store.EventStore) store.EventStore {
			return trace.WrapEventStore(rec, expensesBC, es)
		},
		WrapPayoutsEventStore: func(es store.EventStore) store.EventStore {
			return trace.WrapEventStore(rec, payoutsBC, es)
		},
		WrapExpensesInlineProjection: func(inner cqrspostgres.Projection) cqrspostgres.Projection {
			return trace.WrapInlineProjection(rec, expensesBC, expenseSummariesRead, inner,
				trace.WithProjectionName(expenseSummariesName),
				trace.WithReadModel(expenseSummariesRead),
				trace.WithOperation(projectionUpsertOp),
			)
		},
		WrapPayoutsTxProjection: func(inner consumer.TxProjection) consumer.TxProjection {
			return trace.WrapTxProjection(rec, payoutsBC, inner,
				trace.WithProjectionName(payoutLedgerName),
				trace.WithReadModel(payoutLedgerRead),
				trace.WithOperation(projectionUpsertOp),
			)
		},
		WrapExpensesRelay: func(inner consumer.Reactor) consumer.Reactor {
			return trace.WrapReactor(rec, expensesBC, inner, trace.WithReactorAsRelay())
		},
		WrapPayoutsBankPolicy: func(inner consumer.Reactor) consumer.Reactor {
			return trace.WrapReactor(rec, payoutsBC, inner,
				trace.WithPolicyName(payoutspublic.BankPayoutPolicyName),
			)
		},
		WrapHTTPClient: func(client *http.Client) *http.Client {
			return trace.WrapHTTPClient(rec, payoutsBC, bankPayoutGatewayName, client,
				trace.WithOutboundACL(payoutspublic.BankPayoutGatewayOutboundACL),
			)
		},
		WrapPublisher:      wrapTracePublisher(rec),
		WrapInboundHandler: wrapTraceInboundHandler(rec),
	}
}

func resolveCommandBC(cmd any) string {
	switch cmd.(type) {
	case *expensescommands.SubmitExpense,
		*expensescommands.AttachReceipt,
		*expensescommands.ApproveExpense,
		*expensescommands.RejectExpense:
		return expensesBC
	case *payoutscommands.QueuePayout,
		*payoutscommands.RetryPayout,
		*payoutscommands.RecordPayoutExecuted,
		*payoutscommands.RecordPayoutFailed:
		return payoutsBC
	default:
		return ""
	}
}
