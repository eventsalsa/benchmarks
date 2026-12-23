package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
)

// RegisterCommandHandlers binds public commands and policy domain commands onto the command bus.
func RegisterCommandHandlers(bus *command.Bus, deps Dependencies) error {
	handlers := []struct {
		register func() error
	}{
		{func() error { return command.Register(bus, registerPatronHandler(deps)) }},
		{func() error { return command.Register(bus, updatePatronContactHandler(deps)) }},
		{func() error { return command.Register(bus, erasePatronContactHandler(deps)) }},
		{func() error { return command.Register(bus, clearPatronSuspensionHandler(deps)) }},
		{func() error { return command.Register(bus, newSuspendPatronHandler(deps)) }},
		{func() error { return command.Register(bus, addCopyHandler(deps)) }},
		{func() error { return command.Register(bus, newMarkCopyOnLoanHandler(deps)) }},
		{func() error { return command.Register(bus, restockCopyHandler(deps)) }},
		{func() error { return command.Register(bus, quarantineCopyHandler(deps)) }},
		{func() error { return command.Register(bus, newCheckoutLoanHandler(deps)) }},
		{func() error { return command.Register(bus, returnLoanHandler(deps)) }},
		{func() error { return command.Register(bus, assessLateFeeHandler(deps)) }},
		{func() error { return command.Register(bus, recordReturnAuditHandler(deps)) }},
	}
	for _, item := range handlers {
		if err := item.register(); err != nil {
			return err
		}
	}
	return nil
}

// RegisterQueryHandlers binds published read queries onto the query bus.
func RegisterQueryHandlers(bus *query.Bus, deps Dependencies) error {
	handlers := []struct {
		register func() error
	}{
		{func() error {
			return query.Register(bus, query.Func[publicqueries.GetPatron, publicqueries.PatronView](getPatronQuery(deps)))
		}},
		{func() error {
			return query.Register(bus, query.Func[publicqueries.FindPatronsByEmail, publicqueries.PatronListView](findPatronsByEmailQuery(deps)))
		}},
		{func() error {
			return query.Register(bus, query.Func[publicqueries.GetCopy, publicqueries.CopyView](getCopyQuery(deps)))
		}},
		{func() error {
			return query.Register(bus, query.Func[publicqueries.GetLoan, publicqueries.LoanView](getLoanQuery(deps)))
		}},
		{func() error {
			return query.Register(bus, query.Func[publicqueries.GetLateFee, publicqueries.LateFeeView](getLateFeeQuery(deps)))
		}},
		{func() error {
			return query.Register(bus, query.Func[publicqueries.ListReturnAudits, publicqueries.ReturnAuditListView](listReturnAuditsQuery(deps)))
		}},
	}
	for _, item := range handlers {
		if err := item.register(); err != nil {
			return err
		}
	}
	return nil
}
