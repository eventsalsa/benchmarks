package cqrs

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	persist "eventsalsa.dev/cqrs/persistence"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
	persistence "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
	commandsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/commands/v1"
)

// RegisterCommandHandlers wires all lending command handlers onto bus.
func RegisterCommandHandlers(bus *command.Bus, pool *pgxpool.Pool, outbox persistence.OutboxWriter) error {
	copyAdapter := NewCopyAdapter(pool, outbox)
	patronAdapter := NewPatronAccountAdapter(pool, outbox)
	reservationQueueAdapter := NewReservationQueueAdapter(pool, outbox)

	registerCopy := persist.MustNewCommandHandler(copyAdapter,
		func(cmd commandsv1.RegisterCopy) string { return cmd.CopyID },
		func(state domain.CopyState, cmd commandsv1.RegisterCopy) ([]eventsv1.Event, error) {
			return domain.DecideRegisterCopy(state, domain.RegisterCopy{
				CopyID:       cmd.CopyID,
				ISBN:         cmd.ISBN,
				Title:        cmd.Title,
				RegisteredAt: cmd.RegisteredAt,
			})
		},
	)
	if err := command.Register(bus, registerCopy); err != nil {
		return err
	}

	checkoutCopy := NewCopyCheckoutAdapter(pool, outbox)
	if err := command.Register(bus, checkoutCopy); err != nil {
		return err
	}

	returnCopy := persist.MustNewCommandHandler(copyAdapter,
		func(cmd commandsv1.ReturnCopy) string { return cmd.CopyID },
		func(state domain.CopyState, cmd commandsv1.ReturnCopy) ([]eventsv1.Event, error) {
			return domain.DecideReturnCopy(state, domain.ReturnCopy{
				CopyID:     cmd.CopyID,
				LoanID:     cmd.LoanID,
				PatronID:   cmd.PatronID,
				ReturnedAt: cmd.ReturnedAt,
			})
		},
	)
	if err := command.Register(bus, returnCopy); err != nil {
		return err
	}

	assessLateFee := persist.MustNewCommandHandler(patronAdapter,
		func(cmd domain.AssessLateFee) string { return cmd.PatronID },
		domain.DecideAssessLateFee,
	)
	if err := command.Register(bus, assessLateFee); err != nil {
		return err
	}

	reserveCopy := persist.MustNewCommandHandler(reservationQueueAdapter,
		func(cmd commandsv1.ReserveCopy) string { return cmd.CopyID },
		func(state domain.ReservationQueueState, cmd commandsv1.ReserveCopy) ([]eventsv1.Event, error) {
			return domain.DecideReserveCopy(state, domain.ReserveCopy{
				CopyID:        cmd.CopyID,
				ReservationID: cmd.ReservationID,
				PatronID:      cmd.PatronID,
				PlacedAt:      cmd.PlacedAt,
			})
		},
	)
	if err := command.Register(bus, reserveCopy); err != nil {
		return err
	}

	cancelReservation := persist.MustNewCommandHandler(reservationQueueAdapter,
		func(cmd commandsv1.CancelReservation) string { return cmd.CopyID },
		func(state domain.ReservationQueueState, cmd commandsv1.CancelReservation) ([]eventsv1.Event, error) {
			return domain.DecideCancelReservation(state, domain.CancelReservation{
				CopyID:        cmd.CopyID,
				ReservationID: cmd.ReservationID,
				PatronID:      cmd.PatronID,
				CancelledAt:   cmd.CancelledAt,
			})
		},
	)
	if err := command.Register(bus, cancelReservation); err != nil {
		return err
	}

	offerNextReservation := persist.MustNewCommandHandler(reservationQueueAdapter,
		func(cmd domain.OfferNextReservation) string { return cmd.CopyID },
		domain.DecideOfferNextReservation,
	)
	if err := command.Register(bus, offerNextReservation); err != nil {
		return err
	}

	claimReservation := persist.MustNewCommandHandler(reservationQueueAdapter,
		func(cmd domain.ClaimReservation) string { return cmd.CopyID },
		domain.DecideClaimReservation,
	)
	return command.Register(bus, claimReservation)
}
