package bootstrap

import (
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5/pgxpool"

	auditdomain "github.com/example/library-loans/services/backend/internal/component/audit/domain"
	auditcqrs "github.com/example/library-loans/services/backend/internal/component/audit/infra/cqrs"
	auditpersist "github.com/example/library-loans/services/backend/internal/component/audit/infra/persistence"
	catdomain "github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	catcqrs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/cqrs"
	catpersist "github.com/example/library-loans/services/backend/internal/component/catalog/infra/persistence"
	finesdomain "github.com/example/library-loans/services/backend/internal/component/fines/domain"
	finescqrs "github.com/example/library-loans/services/backend/internal/component/fines/infra/cqrs"
	finespersist "github.com/example/library-loans/services/backend/internal/component/fines/infra/persistence"
	lenddomain "github.com/example/library-loans/services/backend/internal/component/lending/domain"
	lendcqrs "github.com/example/library-loans/services/backend/internal/component/lending/infra/cqrs"
	lendpersist "github.com/example/library-loans/services/backend/internal/component/lending/infra/persistence"
	patdomain "github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	patcqrs "github.com/example/library-loans/services/backend/internal/component/patrons/infra/cqrs"
	patpersist "github.com/example/library-loans/services/backend/internal/component/patrons/infra/persistence"
)

type App struct {
	CommandBus *command.Bus
	QueryBus   *query.Bus
	Crypto     *Crypto
}

type AppOptions struct {
	InnerCommandMiddleware []command.Middleware
	PatronsOutbox          patpersist.OutboxWriter
	LendingOutbox          lendpersist.OutboxWriter
	FinesOutbox            finespersist.OutboxWriter
	WrapPatronAdapter      func(persistence.Adapter[patdomain.Patron, any]) (persistence.Adapter[patdomain.Patron, any], error)
	WrapBookAdapter        func(persistence.Adapter[catdomain.Book, any]) (persistence.Adapter[catdomain.Book, any], error)
	WrapCopyAdapter        func(persistence.Adapter[catdomain.Copy, any]) (persistence.Adapter[catdomain.Copy, any], error)
	WrapLoanAdapter        func(persistence.Adapter[lenddomain.Loan, any]) (persistence.Adapter[lenddomain.Loan, any], error)
	WrapFineAdapter        func(persistence.Adapter[finesdomain.Fine, any]) (persistence.Adapter[finesdomain.Fine, any], error)
	WrapAuditAdapter       func(persistence.Adapter[auditdomain.AuditEntry, any]) (persistence.Adapter[auditdomain.AuditEntry, any], error)
}

func classifyAllErrors(err error) error {
	for _, fn := range []func(error) error{
		patcqrs.ClassifyError,
		catcqrs.ClassifyError,
		lendcqrs.ClassifyError,
		finescqrs.ClassifyError,
		auditcqrs.ClassifyError,
	} {
		if classified := fn(err); classified != nil {
			return command.Reject(classified)
		}
	}
	return err
}

func NewApp(pool *pgxpool.Pool, crypto *Crypto, opts AppOptions) (*App, error) {
	obsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, fmt.Errorf("command observability middleware: %w", err)
	}
	classifierMW, err := command.ErrorClassifierMiddleware(classifyAllErrors)
	if err != nil {
		return nil, fmt.Errorf("command error classifier middleware: %w", err)
	}
	retryMW, err := command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		BaseBackoff: 25 * time.Millisecond,
		RetryIf: func(err error) bool {
			return errors.Is(err, persistence.ErrConcurrencyConflict)
		},
	})
	if err != nil {
		return nil, fmt.Errorf("command retry middleware: %w", err)
	}

	// Required ordering: Observability -> DisallowNested -> [inner/test trace] -> ErrorClassifier -> Retry
	mws := []command.Middleware{obsMW, command.DisallowNestedCommandMiddleware()}
	mws = append(mws, opts.InnerCommandMiddleware...)
	mws = append(mws, classifierMW, retryMW)

	cmdBus, err := command.NewBus(command.WithMiddleware(mws...))
	if err != nil {
		return nil, fmt.Errorf("new command bus: %w", err)
	}

	qryObsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, fmt.Errorf("query observability middleware: %w", err)
	}
	qryBus, err := query.NewBus(query.WithMiddleware(qryObsMW, query.DisallowInCommandMiddleware()))
	if err != nil {
		return nil, fmt.Errorf("new query bus: %w", err)
	}

	patOutbox := opts.PatronsOutbox
	if patOutbox == nil {
		patOutbox = NewSQLOutboxWriter(nil)
	}
	lendOutbox := opts.LendingOutbox
	if lendOutbox == nil {
		lendOutbox = NewSQLOutboxWriter(nil)
	}
	finesOutbox := opts.FinesOutbox
	if finesOutbox == nil {
		finesOutbox = NewSQLOutboxWriter(nil)
	}

	patRepo := patpersist.NewRepo(pool, crypto.KeyStore, crypto.Envelope, crypto.BlindIndex, patOutbox, crypto.CachingKeyring.Invalidate)
	catRepo := catpersist.NewRepo(pool)
	lendRepo := lendpersist.NewRepo(pool, lendOutbox)
	finesRepo := finespersist.NewRepo(pool, finesOutbox)
	auditRepo := auditpersist.NewRepo(pool)

	patAdapter := patRepo.Adapter()
	if opts.WrapPatronAdapter != nil {
		if patAdapter, err = opts.WrapPatronAdapter(patAdapter); err != nil {
			return nil, err
		}
	}
	bookAdapter := catRepo.BookAdapter()
	if opts.WrapBookAdapter != nil {
		if bookAdapter, err = opts.WrapBookAdapter(bookAdapter); err != nil {
			return nil, err
		}
	}
	copyAdapter := catRepo.CopyAdapter()
	if opts.WrapCopyAdapter != nil {
		if copyAdapter, err = opts.WrapCopyAdapter(copyAdapter); err != nil {
			return nil, err
		}
	}
	loanAdapter := lendRepo.Adapter()
	if opts.WrapLoanAdapter != nil {
		if loanAdapter, err = opts.WrapLoanAdapter(loanAdapter); err != nil {
			return nil, err
		}
	}
	fineAdapter := finesRepo.Adapter()
	if opts.WrapFineAdapter != nil {
		if fineAdapter, err = opts.WrapFineAdapter(fineAdapter); err != nil {
			return nil, err
		}
	}
	auditAdapter := auditRepo.Adapter()
	if opts.WrapAuditAdapter != nil {
		if auditAdapter, err = opts.WrapAuditAdapter(auditAdapter); err != nil {
			return nil, err
		}
	}

	if err := patcqrs.Register(cmdBus, qryBus, patRepo, patAdapter); err != nil {
		return nil, err
	}
	if err := catcqrs.Register(cmdBus, qryBus, catRepo, bookAdapter, copyAdapter); err != nil {
		return nil, err
	}
	if err := lendcqrs.Register(cmdBus, qryBus, lendRepo, loanAdapter); err != nil {
		return nil, err
	}
	if err := finescqrs.Register(cmdBus, qryBus, finesRepo, fineAdapter); err != nil {
		return nil, err
	}
	if err := auditcqrs.Register(cmdBus, qryBus, auditRepo, auditAdapter); err != nil {
		return nil, err
	}

	return &App{
		CommandBus: cmdBus,
		QueryBus:   qryBus,
		Crypto:     crypto,
	}, nil
}
