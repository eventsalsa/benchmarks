//go:build integration

package integration_test

import (
	"eventsalsa.dev/cqrs/command"
	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/snapshot"

	"clinic-queue/backend/internal/component/consultation/domain"
	consultationevents "clinic-queue/backend/internal/component/consultation/domain/events/v1"
	consultationcqrs "clinic-queue/backend/internal/component/consultation/infra/cqrs"
	consultationcommands "clinic-queue/backend/internal/component/consultation/public/commands"
	consultationqueries "clinic-queue/backend/internal/component/consultation/public/queries"
	receptionevents "clinic-queue/backend/internal/component/reception/domain/events/v1"
	receptioncqrs "clinic-queue/backend/internal/component/reception/infra/cqrs"
	receptionpersistence "clinic-queue/backend/internal/component/reception/infra/persistence"
	receptioncommands "clinic-queue/backend/internal/component/reception/public/commands"
	receptionqueries "clinic-queue/backend/internal/component/reception/public/queries"
)

func classifyTestCommandError(err error) error {
	if err == nil {
		return nil
	}
	if mapped := receptioncqrs.ClassifyError(err); mapped != err {
		return mapped
	}
	return consultationcqrs.ClassifyError(err)
}

func registerReceptionHandlers(
	commandBus *command.Bus,
	queryBus *query.Bus,
	crypto *testCrypto,
	patientRepo *eventsalsaenc.EventRepository[receptionevents.Event],
	queueEntryRepo *eventsalsaenc.EventRepository[receptionevents.Event],
	kioskTokenRepo *eventsalsaenc.EventRepository[receptionevents.Event],
	snapshots *receptionpersistence.SnapshotRepositories,
	rawSnapshotStore snapshot.Store,
) {
	command.MustRegister[receptioncommands.RegisterPatient](commandBus, &receptioncqrs.RegisterPatientHandler{
		DB:        testPool,
		Patients:  patientRepo,
		Snapshots: snapshots.Patients,
		Keys:      crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.UpdatePatientContact](commandBus, &receptioncqrs.UpdatePatientContactHandler{
		DB:        testPool,
		Patients:  patientRepo,
		Snapshots: snapshots.Patients,
		Keys:      crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.ErasePatient](commandBus, &receptioncqrs.ErasePatientHandler{
		DB:          testPool,
		Patients:    patientRepo,
		Keys:        crypto.receptionKeys,
		Snapshots:   rawSnapshotStore,
		Invalidator: crypto.cachingKeyring,
	})
	command.MustRegister[receptioncommands.CheckInPatient](commandBus, &receptioncqrs.CheckInPatientHandler{
		DB:           testPool,
		QueueEntries: queueEntryRepo,
		Snapshots:    snapshots.QueueEntries,
		Keys:         crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.CallNextPatient](commandBus, &receptioncqrs.CallNextPatientHandler{
		DB:           testPool,
		QueueEntries: queueEntryRepo,
		Snapshots:    snapshots.QueueEntries,
		Keys:         crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.CancelCheckIn](commandBus, &receptioncqrs.CancelCheckInHandler{
		DB:           testPool,
		QueueEntries: queueEntryRepo,
		Snapshots:    snapshots.QueueEntries,
		Keys:         crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.MarkNoShow](commandBus, &receptioncqrs.MarkNoShowHandler{
		DB:           testPool,
		QueueEntries: queueEntryRepo,
		Snapshots:    snapshots.QueueEntries,
		Keys:         crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.IssueKioskToken](commandBus, &receptioncqrs.IssueKioskTokenHandler{
		DB:          testPool,
		KioskTokens: kioskTokenRepo,
		Snapshots:   snapshots.KioskTokens,
		Keys:        crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.RotateKioskToken](commandBus, &receptioncqrs.RotateKioskTokenHandler{
		DB:          testPool,
		KioskTokens: kioskTokenRepo,
		Snapshots:   snapshots.KioskTokens,
		Keys:        crypto.receptionKeys,
	})
	command.MustRegister[receptioncommands.PurgeKioskToken](commandBus, &receptioncqrs.PurgeKioskTokenHandler{
		DB:          testPool,
		KioskTokens: kioskTokenRepo,
		Snapshots:   snapshots.KioskTokens,
		Keys:        crypto.receptionKeys,
		Invalidator: crypto.cachingKeyring,
	})
	query.MustRegister[receptionqueries.GetPatientSummary, receptionqueries.PatientSummary](queryBus, &receptioncqrs.GetPatientSummaryHandler{
		DB:   testPool,
		Keys: crypto.receptionKeys,
	})
	query.MustRegister[receptionqueries.ListQueueEntries, []receptionqueries.QueueEntrySummary](queryBus, &receptioncqrs.ListQueueEntriesHandler{
		DB:   testPool,
		Keys: crypto.receptionKeys,
	})
}

func registerConsultationHandlers(
	commandBus *command.Bus,
	queryBus *query.Bus,
	crypto *testCrypto,
	consultationRepo *eventsalsaenc.EventRepository[consultationevents.Event],
	followUpRepo *eventsalsaenc.EventRepository[consultationevents.Event],
	snapshots *snapshot.Repository[domain.ConsultationState],
	followUpSnapshots *snapshot.Repository[domain.FollowUpState],
	rawSnapshotStore snapshot.Store,
) {
	command.MustRegister[consultationcommands.StartConsultation](commandBus, &consultationcqrs.StartConsultationHandler{
		DB:            testPool,
		Consultations: consultationRepo,
		Snapshots:     snapshots,
		Keys:          crypto.consultationKeys,
	})
	command.MustRegister[consultationcommands.RecordClinicalNote](commandBus, &consultationcqrs.RecordClinicalNoteHandler{
		DB:            testPool,
		Consultations: consultationRepo,
		Snapshots:     snapshots,
		Keys:          crypto.consultationKeys,
	})
	command.MustRegister[consultationcommands.CompleteConsultation](commandBus, &consultationcqrs.CompleteConsultationHandler{
		DB:            testPool,
		Consultations: consultationRepo,
		Snapshots:     snapshots,
		Keys:          crypto.consultationKeys,
	})
	command.MustRegister[consultationcommands.ErasePatientRecords](commandBus, &consultationcqrs.ErasePatientRecordsHandler{
		DB:            testPool,
		Consultations: consultationRepo,
		Keys:          crypto.consultationKeys,
		Snapshots:     rawSnapshotStore,
		Invalidator:   crypto.cachingKeyring,
	})
	command.MustRegister[consultationcommands.ScheduleFollowUp](commandBus, &consultationcqrs.ScheduleFollowUpHandler{
		DB:        testPool,
		FollowUps: followUpRepo,
		Snapshots: followUpSnapshots,
		Keys:      crypto.consultationKeys,
	})
	query.MustRegister[consultationqueries.GetConsultationSummary, consultationqueries.ConsultationSummary](queryBus, &consultationcqrs.GetConsultationSummaryHandler{
		DB:   testPool,
		Keys: crypto.consultationKeys,
	})
	query.MustRegister[consultationqueries.GetFollowUp, consultationqueries.FollowUp](queryBus, &consultationcqrs.GetFollowUpHandler{
		DB:   testPool,
		Keys: crypto.consultationKeys,
	})
}
