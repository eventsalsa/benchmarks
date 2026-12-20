# Consultation Domain Specification

Physician consultation lifecycle bounded context initiated asynchronously from triaged patient events.

## Aggregates

- **Consultation:** Represents one physician consultation for a triaged walk-in ticket, identified deterministically by `consultation_id` derived from `ticket_id` so duplicate integration deliveries remain idempotent.

## Rules

1. `TriagedPatientPolicy` reacts to `triage.integration.patient_triaged.v1` notices and emits a single `StartConsultation` intent using trimmed `ticket_id` as `consultation_id`, carrying trimmed `ticket_id` and `patient_id`, exact `priority`, and `started_at` copied from `assessed_at`.
2. `StartConsultation` requires non-empty `consultation_id`, `ticket_id`, and `patient_id` (after trimming), `priority` in `critical`, `urgent`, or `standard` (exact match), and a non-zero `started_at`; otherwise it is rejected with `ErrInvalidStart`.
3. `StartConsultation` on a new `Consultation` emits `ConsultationStarted` (v1) and transitions status to `started`.
4. `StartConsultation` validates command fields before checking idempotency; a valid `StartConsultation` on an already `started` or `completed` `Consultation` is an idempotent no-op returning zero events and no error so duplicate integration deliveries never fail or emit duplicate events.
5. `HandOverConsultation` requires the consultation to exist in `started` status; if not started it is rejected with `ErrConsultationNotStarted`, and if already `completed` it is rejected with `ErrConsultationAlreadyCompleted`.
6. `HandOverConsultation` requires non-empty `from_physician_id`, `to_physician_id`, and `reason` (after trimming), `from_physician_id != to_physician_id`, and a non-zero `handed_over_at`; otherwise it is rejected with `ErrInvalidHandover`.
7. Valid `HandOverConsultation` emits `ConsultationHandedOver` (v1) and updates `assigned_physician_id` to `to_physician_id`.
8. `CompleteConsultation` requires the consultation to exist in `started` status; if not started it is rejected with `ErrConsultationNotStarted`.
9. `CompleteConsultation` on a consultation already in `completed` status is rejected with `ErrConsultationAlreadyCompleted`.
10. `CompleteConsultation` requires non-empty `physician_id` (after trimming), `disposition` in `discharged`, `admitted`, or `referred` (exact match), and a non-zero `completed_at`; otherwise it is rejected with `ErrInvalidCompletion`.
11. Valid `CompleteConsultation` emits `ConsultationCompleted` (v1) and transitions status to `completed`.

## Read Models

12. `consultations` is updated inline in the write transaction whenever `ConsultationStarted`, `ConsultationHandedOver`, or `ConsultationCompleted` commits, so started, handed-over, and completed consultations are immediately visible to read queries with zero lag.
