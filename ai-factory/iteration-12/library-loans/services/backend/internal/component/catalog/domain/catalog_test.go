package domain_test

import (
	"testing"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	events "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
)

func TestCatalogSpec(t *testing.T) {
	bookSpec := spectest.For(t, domain.InitialBook, domain.EvolveBook)
	copySpec := spectest.For(t, domain.InitialCopy, domain.EvolveCopy)

	t.Run("add book validates metadata", func(t *testing.T) {
		bookSpec.Given().
			When("book-1", domain.AddBook{BookID: "book-1", ISBN: "978-0131103627", Title: "C Programming", Author: "K&R"}, domain.DecideAddBook).
			Then(events.BookAdded{BookID: "book-1", ISBN: "978-0131103627", Title: "C Programming", Author: "K&R"})

		bookSpec.Given().
			When("book-2", domain.AddBook{BookID: "book-2", ISBN: "", Title: "Title", Author: "Author"}, domain.DecideAddBook).
			ThenErrorIs(domain.ErrInvalidBookMetadata)
	})

	t.Run("add copy starts available", func(t *testing.T) {
		copySpec.Given().
			When("copy-1", domain.AddCopy{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-001"}, domain.DecideAddCopy).
			Then(events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-001"})
	})

	t.Run("mark checked out is idempotent and rejects unavailable", func(t *testing.T) {
		copySpec.Given(events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-1"}).
			When("copy-1", domain.MarkCopyCheckedOut{CopyID: "copy-1"}, domain.DecideMarkCopyCheckedOut).
			Then(events.CopyCheckedOut{CopyID: "copy-1"})

		copySpec.Given(
			events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-1"},
			events.CopyCheckedOut{CopyID: "copy-1"},
		).When("copy-1", domain.MarkCopyCheckedOut{CopyID: "copy-1"}, domain.DecideMarkCopyCheckedOut).
			Then()

		copySpec.Given(
			events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-1"},
			events.CopyQuarantined{CopyID: "copy-1", Reason: "returned damaged"},
		).When("copy-1", domain.MarkCopyCheckedOut{CopyID: "copy-1"}, domain.DecideMarkCopyCheckedOut).
			ThenErrorIs(domain.ErrCopyUnavailable)
	})

	t.Run("quarantine and release copy", func(t *testing.T) {
		copySpec.Given(
			events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-1"},
			events.CopyCheckedOut{CopyID: "copy-1"},
		).When("copy-1", domain.QuarantineCopy{CopyID: "copy-1", Reason: "returned damaged"}, domain.DecideQuarantineCopy).
			Then(events.CopyQuarantined{CopyID: "copy-1", Reason: "returned damaged"})

		copySpec.Given(
			events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-1"},
			events.CopyQuarantined{CopyID: "copy-1", Reason: "returned damaged"},
		).When("copy-1", domain.ReleaseCopyFromQuarantine{CopyID: "copy-1"}, domain.DecideReleaseCopyFromQuarantine).
			Then(events.CopyRestocked{CopyID: "copy-1"})

		copySpec.Given(events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-1"}).
			When("copy-1", domain.ReleaseCopyFromQuarantine{CopyID: "copy-1"}, domain.DecideReleaseCopyFromQuarantine).
			ThenErrorIs(domain.ErrCopyNotQuarantined)
	})

	t.Run("retire copy rejects checked_out and is idempotent", func(t *testing.T) {
		copySpec.Given(
			events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-1"},
			events.CopyCheckedOut{CopyID: "copy-1"},
		).When("copy-1", domain.RetireCopy{CopyID: "copy-1"}, domain.DecideRetireCopy).
			ThenErrorIs(domain.ErrCopyCheckedOut)

		copySpec.Given(events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-1"}).
			When("copy-1", domain.RetireCopy{CopyID: "copy-1"}, domain.DecideRetireCopy).
			Then(events.CopyRetired{CopyID: "copy-1"})

		copySpec.Given(
			events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-1"},
			events.CopyRetired{CopyID: "copy-1"},
		).When("copy-1", domain.RetireCopy{CopyID: "copy-1"}, domain.DecideRetireCopy).
			Then()
	})

	t.Run("duplicate book isbn rejected", func(t *testing.T) {
		bookSpec.Given(events.BookAdded{
			BookID: "book-1", ISBN: "978-0131103627", Title: "C Programming", Author: "K&R",
		}).When("book-1", domain.AddBook{
			BookID: "book-1", ISBN: "978-0131103627", Title: "C Programming", Author: "K&R",
		}, domain.DecideAddBook).ThenErrorIs(domain.ErrISBNAlreadyExists)
	})

	t.Run("restock copy transitions and idempotency", func(t *testing.T) {
		copySpec.Given(
			events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-1"},
			events.CopyCheckedOut{CopyID: "copy-1"},
		).When("copy-1", domain.RestockCopy{CopyID: "copy-1"}, domain.DecideRestockCopy).
			Then(events.CopyRestocked{CopyID: "copy-1"})

		copySpec.Given(events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-1"}).
			When("copy-1", domain.RestockCopy{CopyID: "copy-1"}, domain.DecideRestockCopy).
			Then()

		copySpec.Given(
			events.CopyAdded{CopyID: "copy-1", BookID: "book-1", Barcode: "BC-1"},
			events.CopyRetired{CopyID: "copy-1"},
		).When("copy-1", domain.RestockCopy{CopyID: "copy-1"}, domain.DecideRestockCopy).
			ThenErrorIs(domain.ErrCopyUnavailable)
	})

	t.Run("CopyReturnDispositionPolicy routes intact vs damaged", func(t *testing.T) {
		intactCmd := domain.CopyReturnDispositionPolicy(domain.CopyReturnedNotice{CopyID: "c1", Damaged: false})
		if c, ok := intactCmd.(domain.RestockCopy); !ok || c.CopyID != "c1" {
			t.Fatalf("expected RestockCopy{c1}, got %#v", intactCmd)
		}
		damagedCmd := domain.CopyReturnDispositionPolicy(domain.CopyReturnedNotice{CopyID: "c2", Damaged: true})
		if c, ok := damagedCmd.(domain.QuarantineCopy); !ok || c.CopyID != "c2" || c.Reason != "returned damaged" {
			t.Fatalf("expected QuarantineCopy{c2, returned damaged}, got %#v", damagedCmd)
		}
	})
}
