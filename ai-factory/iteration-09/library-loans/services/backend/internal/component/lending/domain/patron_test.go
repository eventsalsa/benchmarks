package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

func TestPatronRegistration(t *testing.T) {
	t0 := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	reg := domain.RegisterPatron{
		PatronID:     "patron-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+1 (555) 010-0001",
		RegisteredAt: t0,
	}

	spec := spectest.For(t, domain.InitialPatron, domain.EvolvePatron)

	spec.When("patron-1", reg, domain.DecideRegisterPatron).
		Then(eventsv1.PatronRegistered{
			PatronID:     "patron-1",
			FullName:     "Ada Lovelace",
			Email:        "ada@example.com",
			Phone:        "+1 (555) 010-0001",
			RegisteredAt: t0,
		}).
		ThenState(func(s domain.PatronState) {
			if !s.Registered || s.FullName != "Ada Lovelace" || s.Email != "ada@example.com" || s.Phone != "+1 (555) 010-0001" || s.ContactErased {
				t.Fatalf("unexpected patron state: %+v", s)
			}
		})

	dup := reg
	dup.FullName = "Duplicate"
	spec.Given(eventsv1.PatronRegistered{
		PatronID: "patron-1", FullName: "Ada", Email: "ada@example.com", Phone: "5550100001", RegisteredAt: t0,
	}).When("patron-1", dup, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrPatronAlreadyRegistered)

	emptyName := reg
	emptyName.FullName = "   "
	spec.When("patron-1", emptyName, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidFullName)

	badEmail := reg
	badEmail.Email = "ada.example.com"
	spec.When("patron-1", badEmail, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidEmail)

	emptyDomain := reg
	emptyDomain.Email = "ada@"
	spec.When("patron-1", emptyDomain, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidEmail)

	emptyLocal := reg
	emptyLocal.Email = "@example.com"
	spec.When("patron-1", emptyLocal, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidEmail)

	multipleAt := reg
	multipleAt.Email = "ada@example.com@extra"
	spec.When("patron-1", multipleAt, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidEmail)

	badPhone := reg
	badPhone.Phone = "123456"
	spec.When("patron-1", badPhone, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidPhone)

	disallowedPhone := reg
	disallowedPhone.Phone = "555-01O-0001"
	spec.When("patron-1", disallowedPhone, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidPhone)

	letterSuffixPhone := reg
	letterSuffixPhone.Phone = "1234567x"
	spec.When("patron-1", letterSuffixPhone, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidPhone)

	formattedPhone := domain.RegisterPatron{
		PatronID:     "patron-8",
		FullName:     "Formatted Phone",
		Email:        "formatted@example.com",
		Phone:        "+1 (555) 010-0001",
		RegisteredAt: t0,
	}
	spec.When("patron-8", formattedPhone, domain.DecideRegisterPatron).
		Then(eventsv1.PatronRegistered{
			PatronID:     "patron-8",
			FullName:     "Formatted Phone",
			Email:        "formatted@example.com",
			Phone:        "+1 (555) 010-0001",
			RegisteredAt: t0,
		})

	sevenDigitPhone := domain.RegisterPatron{
		PatronID:     "patron-7",
		FullName:     "Seven Digit Phone",
		Email:        "seven@example.com",
		Phone:        "1234567",
		RegisteredAt: t0,
	}
	spec.When("patron-7", sevenDigitPhone, domain.DecideRegisterPatron).
		Then(eventsv1.PatronRegistered{
			PatronID:     "patron-7",
			FullName:     "Seven Digit Phone",
			Email:        "seven@example.com",
			Phone:        "1234567",
			RegisteredAt: t0,
		})
}

func TestPatronContactUpdate(t *testing.T) {
	t0 := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	registered := eventsv1.PatronRegistered{
		PatronID: "patron-1", FullName: "Ada", Email: "ada@example.com", Phone: "5550100001", RegisteredAt: t0,
	}
	cmd := domain.UpdatePatronContact{
		PatronID: "patron-1", Email: "ada.new@example.com", Phone: "+1 555 010 0002", UpdatedAt: t1,
	}
	spec := spectest.For(t, domain.InitialPatron, domain.EvolvePatron)

	spec.Given(registered).When("patron-1", cmd, domain.DecideUpdatePatronContact).
		Then(eventsv1.PatronContactUpdated{
			PatronID: "patron-1", Email: "ada.new@example.com", Phone: "+1 555 010 0002", UpdatedAt: t1,
		}).
		ThenState(func(s domain.PatronState) {
			if s.Email != "ada.new@example.com" || s.Phone != "+1 555 010 0002" || !s.UpdatedAt.Equal(t1) {
				t.Fatalf("unexpected updated state: %+v", s)
			}
		})

	spec.When("patron-1", cmd, domain.DecideUpdatePatronContact).ThenErrorIs(domain.ErrPatronNotFound)

	erased := eventsv1.PatronContactErased{PatronID: "patron-1", ErasedAt: t1}
	spec.Given(registered, erased).When("patron-1", cmd, domain.DecideUpdatePatronContact).
		ThenErrorIs(domain.ErrPatronContactErased)

	badEmail := cmd
	badEmail.Email = "@example.com"
	spec.Given(registered).When("patron-1", badEmail, domain.DecideUpdatePatronContact).
		ThenErrorIs(domain.ErrInvalidEmail)

	badPhone := cmd
	badPhone.Phone = "123"
	spec.Given(registered).When("patron-1", badPhone, domain.DecideUpdatePatronContact).
		ThenErrorIs(domain.ErrInvalidPhone)
}

func TestPatronContactErase(t *testing.T) {
	t0 := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	t2 := t1.Add(time.Hour)
	registered := eventsv1.PatronRegistered{
		PatronID: "patron-1", FullName: "Ada", Email: "ada@example.com", Phone: "5550100001", RegisteredAt: t0,
	}
	erased := eventsv1.PatronContactErased{PatronID: "patron-1", ErasedAt: t1}
	spec := spectest.For(t, domain.InitialPatron, domain.EvolvePatron)

	spec.Given(registered).When("patron-1", domain.ErasePatronContact{PatronID: "patron-1", ErasedAt: t1}, domain.DecideErasePatronContact).
		Then(erased).
		ThenState(func(s domain.PatronState) {
			if !s.ContactErased || s.Email != "" || s.Phone != "" {
				t.Fatalf("expected erased contact state, got %+v", s)
			}
		})

	spec.Given(registered, erased).When("patron-1", domain.ErasePatronContact{PatronID: "patron-1", ErasedAt: t2}, domain.DecideErasePatronContact).
		ThenNoEvents()

	spec.When("patron-1", domain.ErasePatronContact{PatronID: "patron-1", ErasedAt: t1}, domain.DecideErasePatronContact).
		ThenErrorIs(domain.ErrPatronNotFound)
}
