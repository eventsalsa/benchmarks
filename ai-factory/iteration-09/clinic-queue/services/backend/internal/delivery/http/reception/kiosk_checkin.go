package reception

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs"
	"github.com/google/uuid"

	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
	ogen "clinicqueue.dev/backend/internal/delivery/http/reception/ogen"
	shared "clinicqueue.dev/backend/internal/delivery/http/shared"
)

// KioskCheckIn is the verified handler behind the kiosk check-in ACL middleware.
func (h *Handler) KioskCheckIn(ctx context.Context, req *ogen.KioskCheckInRequest, _ ogen.KioskCheckInParams) (ogen.KioskCheckInRes, error) {
	credential, ok := shared.KioskCredentialFromContext(ctx)
	if !ok {
		return nil, shared.ErrUnauthorized
	}
	if req.LocationId != credential.LocationID {
		return nil, shared.ErrForbidden
	}
	rawQueueEntryID := req.QueueEntryId.Or("")
	queueEntryID := strings.TrimSpace(rawQueueEntryID)
	if rawQueueEntryID == "" {
		queueEntryID = uuid.NewString()
	}
	patientID := strings.TrimSpace(req.PatientId)
	now := h.now()
	ctx = shared.WithExternal(ctx, "Kiosk")
	ctx = cqrs.WithObservability(ctx, cqrs.Observability{
		TraceID: cqrs.TraceIDFromContext(ctx),
	})
	err := h.commands.Dispatch(ctx, publiccommands.CheckInPatient{
		QueueEntryID: queueEntryID,
		PatientID:    patientID,
		LocationID:   credential.LocationID,
		TicketNumber: req.TicketNumber,
		CheckedInAt:  now,
	})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return &ogen.QueueEntryResponse{
		QueueEntryId: queueEntryID,
		PatientId:    patientID,
		LocationId:   credential.LocationID,
		TicketNumber: req.TicketNumber,
		Status:       "Waiting",
		Priority:     "routine",
		CheckedInAt:  now,
	}, nil
}
