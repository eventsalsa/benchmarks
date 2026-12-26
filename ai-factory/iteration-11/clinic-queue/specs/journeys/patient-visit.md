# Patient Visit Journey

End-to-end visit flow spanning `reception` and `consultations` over NATS JetStream.

1. `reception` owns registration, check-in, and calling the patient into a room, emitting `reception.integration.patient_called.v1` with zero PII.
2. `consultations` asynchronously prepares the consultation from `patient_called.v1`; the clinician starts it, records encrypted notes, and completes it with an outcome.
3. Completing the consultation emits `consultations.integration.consultation_completed.v1` with zero PII; `reception` asynchronously completes the corresponding queue entry.
4. Cross-context propagation target in local E2E is under 5 seconds (idempotent at-least-once delivery).
