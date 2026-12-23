package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"example.com/treasury-ledger/internal/component/compliance/domain"
	compliancepersistence "example.com/treasury-ledger/internal/component/compliance/infra/persistence"
	commands "example.com/treasury-ledger/internal/component/compliance/public/commands/v1"
)

// RegisterHandlers binds compliance public command handlers onto the command bus.
func RegisterHandlers(bus *command.Bus, stores *compliancepersistence.Stores) error {
	requestHandler, err := persistence.NewCommandHandler(
		stores.Adapter,
		func(cmd domain.RequestComplianceReview) string { return cmd.TransferID },
		domain.DecideRequestComplianceReview,
	)
	if err != nil {
		return err
	}
	if err := command.Register[commands.RequestComplianceReview](bus, &RequestComplianceReviewHandler{domain: requestHandler}); err != nil {
		return err
	}
	decisionHandler, err := persistence.NewCommandHandler(
		stores.Adapter,
		func(cmd domain.RecordComplianceDecision) string { return cmd.TransferID },
		domain.DecideRecordComplianceDecision,
	)
	if err != nil {
		return err
	}
	return command.Register[commands.RecordComplianceDecision](bus, &RecordComplianceDecisionHandler{domain: decisionHandler})
}
