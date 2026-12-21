//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/choreo"

	expensespublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public"
	payoutspublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public"
)

type tracePublisher struct {
	next message.Publisher
	rec  *choreo.Recorder
}

func wrapTracePublisher(rec *choreo.Recorder) func(message.Publisher) message.Publisher {
	return func(next message.Publisher) message.Publisher {
		return &tracePublisher{next: next, rec: rec}
	}
}

func (p *tracePublisher) Publish(topic string, messages ...*message.Message) error {
	for _, msg := range messages {
		if msg == nil {
			continue
		}
		if err := p.annotateMessage(msg); err != nil {
			return err
		}
	}
	return p.next.Publish(topic, messages...)
}

func (p *tracePublisher) Close() error {
	return p.next.Close()
}

func (p *tracePublisher) annotateMessage(msg *message.Message) error {
	ctx := msg.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	state, ok := choreo.TraceStateFromContext(ctx)
	if !ok || state.FlowKey == "" {
		return nil
	}
	var ieCtx context.Context
	err := p.rec.BoundedContext(expensesBC).RunInStep(ctx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		BoundaryRole: choreo.BoundaryOutboundACL,
		Name:         expensespublic.ExpenseApprovedV2OutboundACL,
		Contract:     expenseApprovedContract,
	}, func(aclCtx context.Context) error {
		return p.rec.BoundedContext(expensesBC).RunInStep(aclCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryIntegrationEvent,
			Name:         expenseApprovedEventName,
			Contract:     expenseApprovedContract,
		}, func(stepCtx context.Context) error {
			ieCtx = stepCtx
			return nil
		})
	})
	if err != nil || ieCtx == nil {
		return err
	}
	msg.SetContext(ieCtx)
	nextState, _ := choreo.TraceStateFromContext(ieCtx)
	encoded, err := json.Marshal(nextState)
	if err != nil {
		return err
	}
	msg.Metadata.Set(choreoTraceStateHeader, string(encoded))
	return nil
}

func wrapTraceInboundHandler(rec *choreo.Recorder) func(message.NoPublishHandlerFunc) message.NoPublishHandlerFunc {
	return func(next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc {
		return func(msg *message.Message) error {
			state, ok := traceStateFromMessage(msg)
			if !ok || state.FlowKey == "" {
				return next(msg)
			}
			ctx := msg.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			ctx = choreo.WithTraceState(ctx, state)
			return rec.BoundedContext(payoutsBC).RunInStep(ctx, &choreo.Step{
				Kind:         choreo.KindBoundary,
				BoundaryRole: choreo.BoundaryInboundACL,
				Name:         payoutspublic.ExpenseApprovedV2InboundACL,
				Contract:     expenseApprovedContract,
			}, func(aclCtx context.Context) error {
				return rec.BoundedContext(payoutsBC).RunInStep(aclCtx, &choreo.Step{
					Kind: choreo.KindPolicy,
					Name: payoutspublic.ExpenseApprovedPayoutPolicyName,
				}, func(policyCtx context.Context) error {
					msg.SetContext(policyCtx)
					return next(msg)
				})
			})
		}
	}
}

func traceStateFromMessage(msg *message.Message) (choreo.TraceState, bool) {
	if raw := strings.TrimSpace(msg.Metadata.Get(choreoTraceStateHeader)); raw != "" {
		var state choreo.TraceState
		if err := json.Unmarshal([]byte(raw), &state); err == nil {
			return state, true
		}
	}
	if ctx := msg.Context(); ctx != nil {
		return choreo.TraceStateFromContext(ctx)
	}
	return choreo.TraceState{}, false
}
