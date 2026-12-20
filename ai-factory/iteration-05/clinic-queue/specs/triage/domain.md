# Triage Domain Specification

Walk-in clinic intake, nurse triage, and patient contact erasure bounded context.

## Aggregates

- **TriageTicket:** Represents a single walk-in visit identified by `ticket_id` and associated with an encryption subject `patient_id`.

## Rules

1. `CheckInPatient` requires non-empty `ticket_id`, `patient_id`, `patient_name`, `contact_phone`, and `complaint` (after trimming surrounding whitespace), plus a non-zero `checked_in_at` timestamp; otherwise it is rejected with `ErrInvalidCheckIn`.
2. `CheckInPatient` on a new `TriageTicket` emits `PatientCheckedIn` (v1) and records the ticket status as `checked_in`. If `patient_id` already has a persisted erasure tombstone, check-in is rejected with `ErrPatientContactErased` so erased subject DEKs are never resurrected.
3. `CheckInPatient` on an already checked-in or triaged `TriageTicket` with the exact same `patient_id`, `patient_name`, `contact_phone`, and `complaint` (after trimming) is an idempotent no-op returning zero events and no error.
4. `CheckInPatient` on an already checked-in or triaged `TriageTicket` whose `patient_id`, `patient_name`, `contact_phone`, or `complaint` differs from the recorded check-in is rejected with `ErrTicketAlreadyExists`.
5. `contact_phone` is sensitive personal data encrypted per `patient_id` as an erasable field; domain logic operates strictly on plaintext strings. After erasure, historical `PatientCheckedIn` events replay with `contact_phone` redacted to `""` without failing stream replay.
6. `AssessTriage` requires an existing ticket in `checked_in` status; if the ticket has not been checked in yet it is rejected with `ErrTicketNotCheckedIn`.
7. `AssessTriage` on a ticket already in `triaged` status is rejected with `ErrAlreadyTriaged`.
8. `AssessTriage` requires `priority` to be one of `critical`, `urgent`, or `standard` (exact match, not trimmed), `heart_rate_bpm` within `[30, 250]`, `temperature_c10` (tenths of a degree Celsius) within `[320, 440]`, non-empty `assessed_by` (after trimming), and a non-zero `assessed_at`; otherwise it is rejected with `ErrInvalidTriage`.
9. Valid `AssessTriage` emits `PatientTriaged` (v1), transitions ticket status to `triaged`, and triggers publication of `triage.integration.patient_triaged.v1`.
10. `ErasePatientContact` requires an existing ticket in `checked_in` or `triaged` status; if the ticket has not been checked in yet it is rejected with `ErrTicketNotCheckedIn`.
11. `ErasePatientContact` requires a non-zero `erased_at` timestamp; otherwise it is rejected with `ErrInvalidErasure`.
12. `ErasePatientContact` on a ticket whose contact has already been erased is an idempotent no-op returning zero events and no error.
13. Valid `ErasePatientContact` emits `PatientContactErased` (v1), marks `contact_erased = true`, and clears `contact_phone` to `""`.

## Read Models

14. `triage_queue` is updated inline in the write transaction whenever `PatientCheckedIn`, `PatientTriaged`, or `PatientContactErased` commits, storing zero PII (`contact_phone` is never persisted in `triage_queue`), so queue state and erasure flags are immediately visible to read queries with zero lag.
