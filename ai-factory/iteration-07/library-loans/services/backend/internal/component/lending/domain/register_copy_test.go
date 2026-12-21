package domain_test

import (
	"testing"

	"eventsalsa.dev/spectest"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

const (
	copyID1   = "11111111-1111-4111-8111-111111111111"
	copyID2   = "22222222-2222-4222-8222-222222222222"
	loanID1   = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	loanID2   = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	patronID1 = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	patronID2 = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"

	timeT0      = "2026-01-01T10:00:00Z"
	timeDue1Day = "2026-01-02T10:00:00Z"
	timeDue30   = "2026-01-31T10:00:00Z"
	timeDue14   = "2026-01-15T10:00:00Z"
)

func copySpec(t *testing.T) *spectest.Spec[domain.CopyState, eventsv1.Event] {
	t.Helper()
	return spectest.For(t, domain.InitialCopy, domain.EvolveCopy)
}

func TestRule01_RegisterCopy_InvalidCopyIdentifier(t *testing.T) {
	t.Parallel()
	spec := copySpec(t)
	for _, bad := range []string{"", " ", "not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		cmd := domain.RegisterCopy{CopyID: bad, ISBN: "9780306406157", Title: "Dune", RegisteredAt: timeT0}
		spec.When(copyID1, cmd, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrInvalidCopyID)
	}
}

func TestRule02_RegisterCopy_ISBNValidationAndNormalization(t *testing.T) {
	t.Parallel()
	spec := copySpec(t)
	invalid := []string{"", "123456789", "12345678901", "123456789012", "12345678901234", "12345abcde", "978-0-306-40615-X"}
	for _, isbn := range invalid {
		cmd := domain.RegisterCopy{CopyID: copyID1, ISBN: isbn, Title: "Dune", RegisteredAt: timeT0}
		spec.When(copyID1, cmd, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrInvalidISBN)
	}
	valid := []struct {
		raw      string
		expected string
	}{
		{"978-0-306-40615-7", "9780306406157"},
		{"978 0 306 40615 7", "9780306406157"},
		{"0-306-40615-2", "0306406152"},
		{"0306406152", "0306406152"},
	}
	for _, tc := range valid {
		cmd := domain.RegisterCopy{CopyID: copyID1, ISBN: tc.raw, Title: "Dune", RegisteredAt: timeT0}
		spec.When(copyID1, cmd, domain.DecideRegisterCopy).Then(eventsv1.CopyRegistered{
			CopyID:       copyID1,
			ISBN:         tc.expected,
			Title:        "Dune",
			RegisteredAt: timeT0,
		})
	}
}

func TestRule03_RegisterCopy_BlankTitleRejectedAndTrimmed(t *testing.T) {
	t.Parallel()
	spec := copySpec(t)
	for _, title := range []string{"", "   ", "\t\n"} {
		cmd := domain.RegisterCopy{CopyID: copyID1, ISBN: "9780306406157", Title: title, RegisteredAt: timeT0}
		spec.When(copyID1, cmd, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrBlankTitle)
	}
	cmd := domain.RegisterCopy{CopyID: copyID1, ISBN: "9780306406157", Title: "  Dune  ", RegisteredAt: timeT0}
	spec.When(copyID1, cmd, domain.DecideRegisterCopy).ThenState(func(state domain.CopyState) {
		if state.Title != "Dune" {
			t.Fatalf("title = %q, want Dune", state.Title)
		}
	})
}

func TestRule04_RegisterCopy_EmitsCopyRegisteredAndMarksAvailable(t *testing.T) {
	t.Parallel()
	cmd := domain.RegisterCopy{CopyID: copyID1, ISBN: "978-0-306-40615-7", Title: " Dune ", RegisteredAt: timeT0}
	copySpec(t).When(copyID1, cmd, domain.DecideRegisterCopy).Then(eventsv1.CopyRegistered{
		CopyID:       copyID1,
		ISBN:         "9780306406157",
		Title:        "Dune",
		RegisteredAt: timeT0,
	}).ThenState(func(state domain.CopyState) {
		if !state.Registered || state.Status != domain.CopyStatusAvailable {
			t.Fatalf("registered state = %+v, want registered available copy", state)
		}
		if state.ISBN != "9780306406157" || state.Title != "Dune" {
			t.Fatalf("state metadata = %+v", state)
		}
	})
}

func TestRule05_RegisterCopy_DuplicateSameMetadataIsNoop(t *testing.T) {
	t.Parallel()
	given := eventsv1.CopyRegistered{CopyID: copyID1, ISBN: "9780306406157", Title: "Dune", RegisteredAt: timeT0}
	cmd := domain.RegisterCopy{CopyID: copyID1, ISBN: "978-0-306-40615-7", Title: " Dune ", RegisteredAt: "2026-02-01T00:00:00Z"}
	copySpec(t).Given(given).When(copyID1, cmd, domain.DecideRegisterCopy).ThenNoEvents()
}

func TestRule06_RegisterCopy_DuplicateDifferentMetadataRejected(t *testing.T) {
	t.Parallel()
	given := eventsv1.CopyRegistered{CopyID: copyID1, ISBN: "9780306406157", Title: "Dune", RegisteredAt: timeT0}
	diffISBN := domain.RegisterCopy{CopyID: copyID1, ISBN: "0306406152", Title: "Dune", RegisteredAt: timeT0}
	copySpec(t).Given(given).When(copyID1, diffISBN, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrCopyMetadataConflict)

	diffTitle := domain.RegisterCopy{CopyID: copyID1, ISBN: "9780306406157", Title: "Dune Messiah", RegisteredAt: timeT0}
	copySpec(t).Given(given).When(copyID1, diffTitle, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrCopyMetadataConflict)
}

func TestRegisterCopy_SecondCopyIndependent(t *testing.T) {
	t.Parallel()
	cmd := domain.RegisterCopy{CopyID: copyID2, ISBN: "0306406152", Title: "Messiah", RegisteredAt: timeT0}
	copySpec(t).When(copyID2, cmd, domain.DecideRegisterCopy).Then(eventsv1.CopyRegistered{
		CopyID:       copyID2,
		ISBN:         "0306406152",
		Title:        "Messiah",
		RegisteredAt: timeT0,
	})
}
