package bootstrap

import (
	"eventsalsa.dev/cqrs/command"
	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5/pgxpool"

	consultationcqrs "clinic-queue/backend/internal/component/consultation/infra/cqrs"
	consultationcommands "clinic-queue/backend/internal/component/consultation/public/commands"
	consultationqueries "clinic-queue/backend/internal/component/consultation/public/queries"
	receptioncqrs "clinic-queue/backend/internal/component/reception/infra/cqrs"
	receptioncommands "clinic-queue/backend/internal/component/reception/public/commands"
	receptionqueries "clinic-queue/backend/internal/component/reception/public/queries"
)

type busRuntime struct {
	commandBus *command.Bus
	queryBus   *query.Bus
}

func classifyCommandError(err error) error {
	if err == nil {
		return nil
	}
	if mapped := receptioncqrs.ClassifyError(err); mapped != err {
		return mapped
	}
	return consultationcqrs.ClassifyError(err)
}

func newBusRuntime(pool *pgxpool.Pool, crypto *cryptoRuntime, persistenceRuntime *persistenceRuntime) (*busRuntime, error) {
	commandBus, err := command.NewBus(
		command.WithErrorClassifier(classifyCommandError),
		command.WithMiddleware(
			command.ObservabilityMiddleware(),
			command.DisallowNestedCommandMiddleware(),
			command.RetryMiddleware(command.RetryConfig{
				MaxAttempts: 3,
				RetryIf:     eventsalsaenc.IsConcurrencyConflict,
			}),
		),
	)
	if err != nil {
		return nil, err
	}
	queryBus, err := query.NewBus(
		query.WithMiddleware(
			query.ObservabilityMiddleware(),
			query.DisallowInCommandMiddleware(),
		),
	)
	if err != nil {
		return nil, err
	}

	command.MustRegister[receptioncommands.RegisterPatient](commandBus, &receptioncqrs.RegisterPatientHandler{
		DB:        pool,
		Patients:  persistenceRuntime.receptionRepos.Patients,
		Snapshots: persistenceRuntime.receptionSnapshots.Patients,
		Keys:      crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.UpdatePatientContact](commandBus, &receptioncqrs.UpdatePatientContactHandler{
		DB:        pool,
		Patients:  persistenceRuntime.receptionRepos.Patients,
		Snapshots: persistenceRuntime.receptionSnapshots.Patients,
		Keys:      crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.ErasePatient](commandBus, &receptioncqrs.ErasePatientHandler{
		DB:          pool,
		Patients:    persistenceRuntime.receptionRepos.Patients,
		Keys:        crypto.receptionKeys,
		Snapshots:   persistenceRuntime.receptionSnapshotStore,
		Invalidator: crypto.cachingKeyring,
	})
	command.MustRegister[receptioncommands.CheckInPatient](commandBus, &receptioncqrs.CheckInPatientHandler{
		DB:           pool,
		QueueEntries: persistenceRuntime.receptionRepos.QueueEntries,
		Snapshots:    persistenceRuntime.receptionSnapshots.QueueEntries,
		Keys:         crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.CallNextPatient](commandBus, &receptioncqrs.CallNextPatientHandler{
		DB:           pool,
		QueueEntries: persistenceRuntime.receptionRepos.QueueEntries,
		Snapshots:    persistenceRuntime.receptionSnapshots.QueueEntries,
		Keys:         crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.CancelCheckIn](commandBus, &receptioncqrs.CancelCheckInHandler{
		DB:           pool,
		QueueEntries: persistenceRuntime.receptionRepos.QueueEntries,
		Snapshots:    persistenceRuntime.receptionSnapshots.QueueEntries,
		Keys:         crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.MarkNoShow](commandBus, &receptioncqrs.MarkNoShowHandler{
		DB:           pool,
		QueueEntries: persistenceRuntime.receptionRepos.QueueEntries,
		Snapshots:    persistenceRuntime.receptionSnapshots.QueueEntries,
		Keys:         crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.IssueKioskToken](commandBus, &receptioncqrs.IssueKioskTokenHandler{
		DB:          pool,
		KioskTokens: persistenceRuntime.receptionRepos.KioskTokens,
		Snapshots:   persistenceRuntime.receptionSnapshots.KioskTokens,
		Keys:        crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.RotateKioskToken](commandBus, &receptioncqrs.RotateKioskTokenHandler{
		DB:          pool,
		KioskTokens: persistenceRuntime.receptionRepos.KioskTokens,
		Snapshots:   persistenceRuntime.receptionSnapshots.KioskTokens,
		Keys:        crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.PurgeKioskToken](commandBus, &receptioncqrs.PurgeKioskTokenHandler{
		DB:          pool,
		KioskTokens: persistenceRuntime.receptionRepos.KioskTokens,
		Snapshots:   persistenceRuntime.receptionSnapshots.KioskTokens,
		Keys:        crypto.receptionKeys,
		Invalidator: crypto.cachingKeyring,
	})

	command.MustRegister[consultationcommands.StartConsultation](commandBus, &consultationcqrs.StartConsultationHandler{
		DB:            pool,
		Consultations: persistenceRuntime.consultationRepo,
		Snapshots:     persistenceRuntime.consultationSnapshots,
		Keys:          crypto.consultationKeys,
	})
	command.MustRegister[consultationcommands.RecordClinicalNote](commandBus, &consultationcqrs.RecordClinicalNoteHandler{
		DB:            pool,
		Consultations: persistenceRuntime.consultationRepo,
		Snapshots:     persistenceRuntime.consultationSnapshots,
		Keys:          crypto.consultationKeys,
	})
	command.MustRegister[consultationcommands.CompleteConsultation](commandBus, &consultationcqrs.CompleteConsultationHandler{
		DB:            pool,
		Consultations: persistenceRuntime.consultationRepo,
		Snapshots:     persistenceRuntime.consultationSnapshots,
		Keys:          crypto.consultationKeys,
	})
	command.MustRegister[consultationcommands.ErasePatientRecords](commandBus, &consultationcqrs.ErasePatientRecordsHandler{
		DB:            pool,
		Consultations: persistenceRuntime.consultationRepo,
		Keys:          crypto.consultationKeys,
		Snapshots:     persistenceRuntime.consultationSnapshotStore,
		Invalidator:   crypto.cachingKeyring,
	})
	command.MustRegister[consultationcommands.ScheduleFollowUp](commandBus, &consultationcqrs.ScheduleFollowUpHandler{
		DB:        pool,
		FollowUps: persistenceRuntime.followUpRepo,
		Snapshots: persistenceRuntime.followUpSnapshots,
		Keys:      crypto.consultationKeys,
	})

	query.MustRegister[receptionqueries.GetPatientSummary, receptionqueries.PatientSummary](queryBus, &receptioncqrs.GetPatientSummaryHandler{
		DB:   pool,
		Keys: crypto.receptionKeys,
	})
	query.MustRegister[receptionqueries.ListQueueEntries, []receptionqueries.QueueEntrySummary](queryBus, &receptioncqrs.ListQueueEntriesHandler{
		DB:   pool,
		Keys: crypto.receptionKeys,
	})
	query.MustRegister[consultationqueries.GetConsultationSummary, consultationqueries.ConsultationSummary](queryBus, &consultationcqrs.GetConsultationSummaryHandler{
		DB:   pool,
		Keys: crypto.consultationKeys,
	})
	query.MustRegister[consultationqueries.GetFollowUp, consultationqueries.FollowUp](queryBus, &consultationcqrs.GetFollowUpHandler{
		DB:   pool,
		Keys: crypto.consultationKeys,
	})

	return &busRuntime{commandBus: commandBus, queryBus: queryBus}, nil
}
