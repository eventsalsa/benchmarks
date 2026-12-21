package domain

import eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"

// PatronAccountState is the folded state of the PatronAccount aggregate.
type PatronAccountState struct {
	ID            string
	BalanceCents  int64
	AssessedLoans map[string]int64
}

// InitialPatronAccount returns the empty aggregate state for a patron ID.
func InitialPatronAccount(id string) PatronAccountState {
	return PatronAccountState{ID: id, AssessedLoans: map[string]int64{}}
}

// EvolvePatronAccount folds a domain event into PatronAccount state.
func EvolvePatronAccount(state PatronAccountState, event eventsv1.Event) PatronAccountState {
	ev, ok := event.(eventsv1.LateFeeAssessed)
	if !ok {
		return state
	}
	if state.AssessedLoans == nil {
		state.AssessedLoans = map[string]int64{}
	}
	assessed := make(map[string]int64, len(state.AssessedLoans)+1)
	for loanID, fee := range state.AssessedLoans {
		assessed[loanID] = fee
	}
	if _, exists := assessed[ev.LoanID]; exists {
		return state
	}
	assessed[ev.LoanID] = ev.FeeCents
	state.AssessedLoans = assessed
	state.BalanceCents += ev.FeeCents
	return state
}
