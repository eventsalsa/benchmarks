# Patient Visit Journey

1. Registration completes within one HTTP request, and the patient directory reflects the new patient immediately through the inline projection.
2. Queue check-in succeeds only after registration and records the queue board entry inline.
3. Calling a patient publishes `reception.integration.patient_called.v1` and opens a consultation in the consultation context within 2 seconds of the queue call completing.
4. Erasing a patient publishes `reception.integration.patient_erased.v1`, destroys patient-scoped keys, deletes patient snapshots, and redacts all consultations for that patient within 2 seconds of the erasure request completing.
5. All cross-context delivery uses the in-process Watermill gochannel broker with at-least-once downstream handling and idempotent policy commands.
