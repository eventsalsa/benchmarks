# Patient Visit Journey

1. Cross-context handoff from `reception.CallPatient` to `consultation.OpenConsultation` travels asynchronously over the message broker via `reception.integration.patient_called.v1` with `triage_reason` sealed in a stateless `SealedPayload`.
2. Completion handoff from `consultation.RecordConsultation` to `reception.CompleteQueueEntry` travels asynchronously over the message broker via `consultation.integration.consultation_recorded.v1`.
3. Target end-to-end propagation latency between `PatientCalled` / `ConsultationRecorded` commit and the peer context's inline read model update is under 5 seconds under normal load.
4. Duplicate delivery of either integration contract is absorbed idempotently by the target aggregate (`OpenConsultation` / `CompleteQueueEntry`).
