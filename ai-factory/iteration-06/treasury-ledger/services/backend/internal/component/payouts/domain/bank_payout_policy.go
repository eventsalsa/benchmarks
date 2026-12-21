package domain

import "fmt"

// BankPayoutOutcome captures the BankPayoutGateway response relevant to policy decisions.
type BankPayoutOutcome struct {
	TransportError string
	Reference      string
	DeclineReason  string
	StatusCode     int
}

// BankPayoutDecision is the pure dispatch intent produced by BankPayoutPolicy.
type BankPayoutDecision struct {
	Command     any
	RetryReason string
	Retryable   bool
}

// BankPayoutPolicy maps BankPayoutGateway outcomes onto payout commands or retryable faults.
type BankPayoutPolicy struct{}

// Name returns the policy name declared in the choreography specification.
func (BankPayoutPolicy) Name() string {
	return "BankPayoutPolicy"
}

// Decide evaluates the gateway outcome for payout and returns the follow-up command or retry signal.
func (BankPayoutPolicy) Decide(
	payout Payout,
	outcome BankPayoutOutcome,
	executedAt string,
	failedAt string,
) BankPayoutDecision {
	if outcome.TransportError != "" {
		return BankPayoutDecision{Retryable: true, RetryReason: outcome.TransportError}
	}

	switch {
	case outcome.StatusCode >= 200 && outcome.StatusCode < 300:
		return BankPayoutDecision{Command: RecordPayoutExecuted{
			PayoutID:   payout.ID,
			GatewayRef: outcome.Reference,
			ExecutedAt: executedAt,
		}}
	case outcome.StatusCode == 400 || outcome.StatusCode == 422:
		reason := outcome.DeclineReason
		if reason == "" {
			reason = "declined by bank payout gateway"
		}
		return BankPayoutDecision{Command: RecordPayoutFailed{
			PayoutID: payout.ID,
			Reason:   reason,
			FailedAt: failedAt,
		}}
	default:
		return BankPayoutDecision{
			Retryable:   true,
			RetryReason: fmt.Sprintf("bank payout gateway status %d", outcome.StatusCode),
		}
	}
}
