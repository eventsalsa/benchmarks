package domain_test

import (
	"testing"

	"eventsalsa.dev/spectest"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func copySpec(t *testing.T) *spectest.Spec[domain.Copy, domain.CopyEvent] {
	t.Helper()
	return spectest.For(t, domain.InitialCopy, domain.EvolveCopy)
}

func TestRegisterCopy_Rules1to7(t *testing.T) {
	spec := copySpec(t)
	streamID := "11111111-1111-4111-8111-111111111111"
	valid := domain.RegisterCopy{
		CopyID:            streamID,
		ISBN:              "978-0134190440",
		Title:             "The Go Programming Language",
		DailyLateFeeCents: 50,
		MaxLoanDays:       7,
	}
	registered := v1.CopyRegistered{
		CopyID:            valid.CopyID,
		ISBN:              valid.ISBN,
		Title:             valid.Title,
		DailyLateFeeCents: valid.DailyLateFeeCents,
		MaxLoanDays:       valid.MaxLoanDays,
	}

	// Rule 1: empty/whitespace ISBN is rejected with ErrInvalidISBN.
	invalidISBN := valid
	invalidISBN.ISBN = "   "
	spec.When(streamID, invalidISBN, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrInvalidISBN)

	// Rule 2: empty/whitespace title is rejected with ErrInvalidTitle.
	invalidTitle := valid
	invalidTitle.Title = ""
	spec.When(streamID, invalidTitle, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrInvalidTitle)

	// Rule 3: negative daily_late_fee_cents is rejected with ErrNegativeDailyLateFee.
	negativeFee := valid
	negativeFee.DailyLateFeeCents = -1
	spec.When(streamID, negativeFee, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrNegativeDailyLateFee)

	// Rule 4: non-positive max_loan_days is rejected with ErrInvalidMaxLoanDays.
	zeroDays := valid
	zeroDays.MaxLoanDays = 0
	spec.When(streamID, zeroDays, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrInvalidMaxLoanDays)

	// Rule 5: conflicting attributes for an existing copy are rejected with ErrCopyAlreadyExists.
	conflict := valid
	conflict.Title = "Another Title"
	spec.Given(registered).When(streamID, conflict, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrCopyAlreadyExists)

	// Rule 5 validation ordering: invalid input is reported before an existing-copy conflict.
	conflictInvalid := conflict
	conflictInvalid.ISBN = " "
	spec.Given(registered).When(streamID, conflictInvalid, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrInvalidISBN)

	// Rule 6: identical attributes for an existing copy are an idempotent no-op.
	spec.Given(registered).When(streamID, valid, domain.DecideRegisterCopy).ThenNoEvents()

	// Rule 7: a new copy emits CopyRegistered and becomes available.
	spec.When(streamID, valid, domain.DecideRegisterCopy).
		Then(registered).
		ThenState(func(state domain.Copy) {
			if state.Status != domain.CopyStatusAvailable {
				t.Fatalf("status = %q, want %q", state.Status, domain.CopyStatusAvailable)
			}
			if state.ISBN != valid.ISBN || state.Title != valid.Title {
				t.Fatalf("unexpected registered state: %+v", state)
			}
		})
}
