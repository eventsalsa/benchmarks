# Clinic Visit Journey

Coordinates a patient visit from registration and FIFO queue check-in in `reception` through consultation completion in `consultations`.

## Cross-Context Notes

1. `reception.CallNextPatient` publishes `reception.integration.patient_called.v1` asynchronously over NATS JetStream (zero PII).
2. `consultations` consumes the contract via `PatientCalled Inbound ACL` and persists `called_tickets` (eventual consistency target < 5s).
3. Once the ticket is recorded as called, a clinician starts, documents, records an outcome for, and completes the consultation in `consultations`.
