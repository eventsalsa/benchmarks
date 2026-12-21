# Reception Domain Specification

`reception` owns patient registration, clinic waiting-queue intake, and calling waiting patients forward to consultation rooms.

## Patient Registration Rules

1. `RegisterPatient` requires non-empty `patient_id`, `full_name`, `email`, and `phone`; otherwise it refuses with `"missing patient details"`.
2. Each `patient_id` may be registered at most once; attempting to register an already registered `patient_id` refuses with `"patient already registered"`.
3. Canonicalized patient `email` and `phone` values are unique across active patients; registering a duplicate email or phone refuses with `"duplicate patient contact"` inside the write transaction.
4. `PatientRegistered` records `full_name`, `email`, and `phone` as erasable sensitive PII encrypted under the subject DEK scoped to `patient_id`.
5. `patient_directory` updates synchronously within the `RegisterPatient` transaction so registered patients are immediately searchable by exact canonicalized email or phone and visible to check-in guards.

## Queue Check-In Rules

1. `CheckInPatient` requires non-empty `clinic_id`, `visit_id`, and `patient_id`; otherwise it refuses with `"invalid check-in"`.
2. `CheckInPatient` requires `patient_id` to exist in the same-transaction `patient_directory` lookup table; otherwise it refuses with `"unknown patient"`.
3. Re-submitting `CheckInPatient` with a `visit_id` that is already waiting or already called in that clinic queue is an idempotent no-op emitting zero events.
4. Accepted check-ins append `PatientCheckedIn` to the clinic's FIFO waiting list and update `queue_board` inline within the same transaction.

## Calling Next Patient Rules

1. `CallNextPatient` requires non-empty `clinic_id` and non-empty `room`; otherwise it refuses with `"invalid room"`.
2. When no waiting visits exist in the clinic queue, `CallNextPatient` refuses with `"queue is empty"`.
3. When waiting visits exist, `CallNextPatient` pops the earliest waiting visit (FIFO order), emits `PatientCalled` containing only opaque identifiers and room metadata (zero patient PII), and updates `queue_board` inline.
4. Committed `PatientCalled` events publish `reception.integration.patient_called.v1` asynchronously via `"PatientCalled Outbound ACL"`.

## Read Freshness SLAs

1. `patient_directory` and `queue_board` are inline projections and reflect committed writes immediately on subsequent reads.
