# Walk-In Care Journey

Cross-context walk-in clinic workflow connecting `triage` and `consultation` via `triage.integration.patient_triaged.v1`.

## Coordination & SLA

1. Once `triage.AssessTriage` commits `PatientTriaged`, the sequential `consumer.Reactor` relay publishes `triage.integration.patient_triaged.v1` asynchronously over Watermill; `consultation` starts the visit consultation without blocking the nurse's triage response.
2. Under normal monolith load, `consultation` reaches `ConsultationStarted` and updates `consultations` within `5s` of triage commit.
3. Duplicate deliveries of `triage.integration.patient_triaged.v1` are absorbed idempotently by `StartConsultation` without emitting duplicate `ConsultationStarted` events or failing the consultation workflow.
4. No patient contact PII crosses from `triage` to `consultation`; `triage.integration.patient_triaged.v1` carries only `ticket_id`, `patient_id`, `priority`, and `assessed_at`.
