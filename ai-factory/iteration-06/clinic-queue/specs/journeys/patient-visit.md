# Patient Visit Journey

End-to-end journey connecting `reception` intake with `consultation` clinical documentation.

1. A receptionist registers a patient, checks them into the clinic queue (with duplicate check-in handled as an idempotent no-op), and calls the next waiting patient into a room.
2. `reception` publishes `reception.integration.patient_called.v1` asynchronously without patient PII; `consultation` receives it via `"PatientCalled Inbound ACL"` and opens the consultation within 5 seconds.
3. A clinician records encrypted clinical notes under the patient's `erasable` key scope (`by: patient_id`).
