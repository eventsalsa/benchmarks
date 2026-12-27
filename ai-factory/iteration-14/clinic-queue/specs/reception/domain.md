# Reception Domain Rules

## Ubiquitous Language

- **Patient**: A clinic visitor identified by an opaque `patient_id` UUID whose personal attributes (`full_name`, `date_of_birth`, `contact_phone`, `contact_email`) are erasable under GDPR.
- **QueueEntry**: One visit slot in a single `clinic_day` queue (`waiting`, `called`, `cancelled`, `no_show`). Contains no personal data beyond the opaque `patient_id`.
- **KioskCredential**: A revocable, expiring credential issued to a self-service clinic kiosk (`kiosk_id`).
- **Non-goals**: Billing, prescriptions, multi-clinic scheduling, and external notification delivery are out of scope for Release 1.

## Business Rules

1. `RegisterPatient` requires non-empty `full_name`, a valid calendar date `date_of_birth` not in the future, and a non-empty `contact_phone` (`contact_email` is optional and, when supplied, must contain a valid email format). Invalid input is rejected with `invalid patient details`.
2. Duplicate patient registration matching an existing active patient's normalized `contact_phone` or `contact_email` is rejected with `duplicate patient identity`. Erased patients no longer hold searchable contact identifiers and do not block re-registration of a new patient record.
3. All patient personal fields (`full_name`, `date_of_birth`, `contact_phone`, `contact_email`) are classified `@encrypt(erasable, by: patient_id)` so erasing a patient destroys that subject's encryption key and renders historical values unrecoverable.
4. `ErasePatientData` rejects unknown `patient_id` values with `patient not found`. Calling `ErasePatientData` on an already erased patient succeeds as a zero-event idempotent no-op.
5. `ErasePatientData` permanently marks the patient as erased, scrubs all searchable personal data and contact identifiers, keeps the opaque `patient_id` and queue history intact, and publishes `reception.integration.patient_erased.v1` containing only `patient_id` and `erased_at`.
6. `CheckInPatient` requires an existing, non-erased patient (`patient not found or erased`), a valid `priority` of `normal`, `urgent`, or `emergency` (legacy Release 1 `standard` is accepted and ranked identically to `normal`; any other value rejects with `invalid queue priority`), and zero existing active (`waiting` or `called`) queue entries for that patient (`patient already active in queue`).
7. When initiated by a `Kiosk`, `CheckInPatient` may only specify `normal` (or legacy `standard`) priority; requesting `urgent` or `emergency` from a `Kiosk` rejects with `kiosk may only check in normal priority`.
8. `EscalateQueueEntryPriority` allows a `Receptionist` or `Clinician` to escalate a `waiting` queue entry strictly upward (`normal`/`standard` -> `urgent` or `emergency`; `urgent` -> `emergency`) with a non-empty operational `reason` (max 200 characters, non-PII). Missing or non-waiting entries reject with `queue entry not waiting`; unknown priorities reject with `invalid queue priority`; same-tier targets, downgrades, or empty/overlong reasons reject with `invalid triage escalation`.
9. Queue numbers start at `1` per `clinic_day` (UTC date `YYYY-MM-DD`) and strictly increase within the day without reusing numbers from cancelled or no-show visits.
10. `CallNextPatient` selects the single highest-priority waiting entry (`emergency` ahead of `urgent`, `urgent` ahead of `normal`/`standard`), breaking ties by earliest `checked_in_at` and then lowest `queue_number`, transitions it to `called`, records `called_by` and `called_at`, and publishes `reception.integration.patient_called.v2` carrying the entry's current triage tier (`priority`, zero PII). If no `waiting` entry exists, it rejects with `no waiting patient in queue`.
11. `CancelQueueEntry` transitions an entry from `waiting` or `called` to `cancelled` with a non-empty `reason` code (`patient_request`, `staff_request`, `duplicate`, or `other`). Cancelling an already `cancelled` or `no_show` entry rejects with `queue entry cannot be cancelled`.
12. `MarkQueueEntryNoShow` transitions an entry strictly from `called` to `no_show`. Attempting to mark a `waiting`, `cancelled`, or `no_show` entry rejects with `queue entry must be called before marking no-show`.
13. `RecordSpecialistReferral` reacts to `consultations.integration.referral_requested.v1` and records `specialist_referral_requested = true`, `referral_specialty`, and `referral_requested_at` on the matching `QueueEntry` (zero PII; idempotent no-op if already recorded for the same `consultation_id`). Existing Release 1 queue entries and completed visits without referral records remain readable and unaffected.
14. `IssueKioskCredential` requires non-empty `kiosk_id` and `label` and a future `expires_at` (`invalid kiosk credential parameters`). It generates a high-entropy secret returned strictly once to the issuing `Receptionist`; only a non-reversible verifier is retained.
15. `VerifyKioskCredential` verifies the presented credential ID and secret against active, non-expired credentials using constant-time comparison. Missing, expired, revoked, or mismatched credentials reject with `invalid or inactive kiosk credential` without revealing which check failed.

## Context Boundaries

- Owns patient registration, queue lifecycle, triage escalation, kiosk credentials, specialist referral notation on queue entries, and GDPR erasure initiation.
- Publishes `reception.integration.patient_called.v2` (retaining `v1` declaration for backward compatibility) and `reception.integration.patient_erased.v1`, and consumes `consultations.integration.referral_requested.v1` — all carrying strictly opaque IDs, non-PII triage/specialty codes, staff identifiers, and timestamps (zero PII).

## Read Consumers & SLAs

1. `patient_summaries` (`inline`): immediately consistent after `RegisterPatient` and `ErasePatientData`. Returns decrypted personal fields for active patients and a redacted status (`erased: true`, personal fields omitted/null) after erasure.
2. `queue_board` (`inline`): immediately consistent queue listing filtered by `clinic_day` and optional `status`, ordered by triage tier (`emergency`, `urgent`, `normal`/`standard`), `checked_in_at`, and `queue_number`. Includes `specialist_referral_requested`, `referral_specialty`, and `referral_requested_at` when present, plus latest escalation metadata. Contains zero PII.
3. `kiosk_credentials_view` (`inline`): immediately consistent listing of kiosk credential metadata (`credential_id`, `kiosk_id`, `label`, `status`, `expires_at`, `issued_at`, `last_verified_at`), never returning credential secrets or hashes.
