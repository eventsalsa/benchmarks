package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

const (
	copyID    = "copy-1"
	loanID    = "loan-1"
	patronID  = "patron-1"
	patron2ID = "patron-2"
	librID    = "librarian-1"
)

func newSpec(t *testing.T) *spectest.Spec[domain.LoanCopy, domain.Event] {
	t.Helper()
	return spectest.For(t, domain.Initial, domain.Evolve)
}

func catalogedEvent() eventsv1.CopyCataloged {
	return eventsv1.CopyCataloged{
		CopyID:      copyID,
		ISBN:        "978-0-00-000000-0",
		Title:       "The Go Programming Language",
		CatalogedBy: librID,
		CatalogedAt: "2026-01-01T10:00:00Z",
	}
}

func checkedOutEvent() eventsv1.LoanCheckedOut {
	return eventsv1.LoanCheckedOut{
		CopyID:       copyID,
		LoanID:       loanID,
		PatronID:     patronID,
		CheckedOutAt: "2026-01-02T10:00:00Z",
		DueAt:        "2026-01-16T10:00:00Z",
	}
}

func validCatalog() domain.CatalogCopy {
	return domain.CatalogCopy{
		CopyID:      copyID,
		ISBN:        "978-0-00-000000-0",
		Title:       "The Go Programming Language",
		CatalogedBy: librID,
		CatalogedAt: "2026-01-01T10:00:00Z",
	}
}

func validCheckout() domain.CheckoutCopy {
	return domain.CheckoutCopy{
		CopyID:       copyID,
		LoanID:       loanID,
		PatronID:     patronID,
		CheckedOutAt: "2026-01-02T10:00:00Z",
		DueAt:        "2026-01-16T10:00:00Z",
	}
}

func TestRule01CatalogValidation(t *testing.T) {
	spec := newSpec(t)
	trimmed := validCatalog()
	trimmed.CopyID = "  " + copyID + "  "
	trimmed.ISBN = "  978-0-00-000000-0  "
	trimmed.Title = "  The Go Programming Language  "
	trimmed.CatalogedBy = "  " + librID + "  "
	trimmed.CatalogedAt = "  2026-01-01T10:00:00Z  "
	spec.When(copyID, trimmed, domain.DecideCatalogCopy).
		Then(catalogedEvent()).
		ThenState(func(s domain.LoanCopy) {
			if s.Status != domain.StatusAvailable || s.ISBN != catalogedEvent().ISBN ||
				s.Title != catalogedEvent().Title || s.CatalogedBy != librID {
				t.Fatalf("unexpected state: %+v", s)
			}
		})

	mutations := []func(*domain.CatalogCopy){
		func(c *domain.CatalogCopy) { c.CopyID = "  " },
		func(c *domain.CatalogCopy) { c.ISBN = "" },
		func(c *domain.CatalogCopy) { c.Title = "\t" },
		func(c *domain.CatalogCopy) { c.CatalogedBy = "" },
		func(c *domain.CatalogCopy) { c.CatalogedAt = "" },
		func(c *domain.CatalogCopy) { c.CatalogedAt = "not-a-timestamp" },
		func(c *domain.CatalogCopy) { c.CatalogedAt = "2026-01-01" },
	}
	for _, mutate := range mutations {
		cmd := validCatalog()
		mutate(&cmd)
		spec.When(copyID, cmd, domain.DecideCatalogCopy).ThenErrorIs(domain.ErrInvalidCopyMetadata)
	}
}

func TestRule02CatalogAlreadyExists(t *testing.T) {
	spec := newSpec(t)
	spec.Given(catalogedEvent()).When(copyID, validCatalog(), domain.DecideCatalogCopy).
		ThenErrorIs(domain.ErrCopyAlreadyCataloged)
}

func TestRule03CheckoutValidationAndWindow(t *testing.T) {
	spec := newSpec(t)
	given := spec.Given(catalogedEvent())

	given.When(copyID, validCheckout(), domain.DecideCheckoutCopy).
		Then(checkedOutEvent()).
		ThenState(func(s domain.LoanCopy) {
			if s.Status != domain.StatusCheckedOut || s.ActiveLoanID != loanID || s.BorrowerID != patronID {
				t.Fatalf("unexpected state: %+v", s)
			}
		})

	exactWindow := validCheckout()
	exactWindow.CheckedOutAt = "2026-01-01T10:00:00Z"
	exactWindow.DueAt = time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC).Format(time.RFC3339)
	given.When(copyID, exactWindow, domain.DecideCheckoutCopy).
		Then(eventsv1.LoanCheckedOut{
			CopyID:       copyID,
			LoanID:       loanID,
			PatronID:     patronID,
			CheckedOutAt: exactWindow.CheckedOutAt,
			DueAt:        exactWindow.DueAt,
		})

	tooLong := exactWindow
	tooLong.DueAt = time.Date(2026, 1, 31, 10, 0, 1, 0, time.UTC).Format(time.RFC3339)
	given.When(copyID, tooLong, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrInvalidLoanRequest)

	sameInstant := validCheckout()
	sameInstant.DueAt = sameInstant.CheckedOutAt
	given.When(copyID, sameInstant, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrInvalidLoanRequest)

	before := validCheckout()
	before.DueAt = "2026-01-01T09:59:59Z"
	given.When(copyID, before, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrInvalidLoanRequest)

	invalidCommands := []domain.CheckoutCopy{
		{CopyID: " ", LoanID: loanID, PatronID: patronID, CheckedOutAt: "2026-01-02T10:00:00Z", DueAt: "2026-01-03T10:00:00Z"},
		{CopyID: copyID, LoanID: "", PatronID: patronID, CheckedOutAt: "2026-01-02T10:00:00Z", DueAt: "2026-01-03T10:00:00Z"},
		{CopyID: copyID, LoanID: loanID, PatronID: " ", CheckedOutAt: "2026-01-02T10:00:00Z", DueAt: "2026-01-03T10:00:00Z"},
		{CopyID: copyID, LoanID: loanID, PatronID: patronID, CheckedOutAt: "bad", DueAt: "2026-01-03T10:00:00Z"},
		{CopyID: copyID, LoanID: loanID, PatronID: patronID, CheckedOutAt: "2026-01-02T10:00:00Z", DueAt: "bad"},
	}
	for _, cmd := range invalidCommands {
		given.When(copyID, cmd, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrInvalidLoanRequest)
	}
}

func TestRule04CheckoutUncataloged(t *testing.T) {
	newSpec(t).When(copyID, validCheckout(), domain.DecideCheckoutCopy).
		ThenErrorIs(domain.ErrCopyNotFound)
}

func TestRule05CheckoutUnavailableStatuses(t *testing.T) {
	spec := newSpec(t)
	histories := [][]domain.Event{
		{catalogedEvent(), checkedOutEvent()},
		{catalogedEvent(), checkedOutEvent(), returnedEvent("good")},
		{catalogedEvent(), checkedOutEvent(), returnedEvent("damaged"), quarantinedEvent()},
	}
	for _, history := range histories {
		spec.Given(history...).When(copyID, validCheckout(), domain.DecideCheckoutCopy).
			ThenErrorIs(domain.ErrCopyNotAvailable)
	}
}
