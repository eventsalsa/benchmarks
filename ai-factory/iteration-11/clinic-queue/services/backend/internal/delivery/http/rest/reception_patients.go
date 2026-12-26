package rest

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/query"
	"google.golang.org/protobuf/types/known/timestamppb"

	cmdv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	qv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/http/rest/gen"
)

func mapPatient(v *qv1.PatientView) gen.PatientResponse {
	return gen.PatientResponse{
		PatientID:     v.GetPatientId(),
		FullName:      v.GetFullName(),
		Email:         v.GetEmail(),
		Phone:         v.GetPhone(),
		DateOfBirth:   v.GetDateOfBirth(),
		Erased:        v.GetErased(),
		ErasureReason: optString(v.GetErasureReason()),
		RegisteredAt:  fmtTS(v.GetRegisteredAt()),
		ErasedAt:      optString(fmtTS(v.GetErasedAt())),
	}
}

func generateKioskSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// RegisterPatient registers a new patient (Receptionist).
func (s *Server) RegisterPatient(ctx context.Context, req *gen.RegisterPatientRequest) (gen.RegisterPatientRes, error) {
	pid := uuid.New().String()
	now := time.Now().UTC()
	err := s.receptionCmd.Dispatch(ctx, &cmdv1.RegisterPatient{
		PatientId:    pid,
		FullName:     req.FullName,
		Email:        req.Email,
		Phone:        req.Phone,
		DateOfBirth:  req.DateOfBirth,
		RegisteredAt: timestamppb.New(now),
	})
	if err != nil {
		return mapDomainError(err), nil
	}
	view, err := query.Execute[*qv1.PatientView](ctx, s.receptionQuery, &qv1.GetPatient{PatientId: pid})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapPatient(view)
	return &resp, nil
}

// GetPatient returns a patient view (Receptionist).
func (s *Server) GetPatient(ctx context.Context, params gen.GetPatientParams) (gen.GetPatientRes, error) {
	view, err := query.Execute[*qv1.PatientView](ctx, s.receptionQuery, &qv1.GetPatient{PatientId: params.PatientID})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapPatient(view)
	return &resp, nil
}

// IssueKioskCredential issues a new self-service kiosk token returning the plaintext token once (Receptionist).
func (s *Server) IssueKioskCredential(ctx context.Context, req gen.OptIssueKioskCredentialRequest, params gen.IssueKioskCredentialParams) (gen.IssueKioskCredentialRes, error) {
	ttl := 24 * time.Hour
	if req.Set && req.Value.TTLSeconds.Set && req.Value.TTLSeconds.Value > 0 {
		ttl = time.Duration(req.Value.TTLSeconds.Value) * time.Second
	}
	token, err := generateKioskSecret()
	if err != nil {
		return errRes(http.StatusInternalServerError, "internal error"), nil
	}
	cid := uuid.New().String()
	now := time.Now().UTC()
	exp := now.Add(ttl)

	if err := s.receptionCmd.Dispatch(ctx, &cmdv1.IssueKioskCredential{
		PatientId:    params.PatientID,
		CredentialId: cid,
		TokenHash:    hashKioskToken(token),
		IssuedAt:     timestamppb.New(now),
		ExpiresAt:    timestamppb.New(exp),
	}); err != nil {
		return mapDomainError(err), nil
	}
	return &gen.IssueKioskCredentialResponse{
		CredentialID: cid,
		PatientID:    params.PatientID,
		Token:        token,
		ExpiresAt:    exp.Format(time.RFC3339),
	}, nil
}

// RevokeKioskCredential revokes a kiosk credential (Receptionist).
func (s *Server) RevokeKioskCredential(ctx context.Context, params gen.RevokeKioskCredentialParams) (gen.RevokeKioskCredentialRes, error) {
	if err := s.receptionCmd.Dispatch(ctx, &cmdv1.RevokeKioskCredential{
		PatientId:    params.PatientID,
		CredentialId: params.CredentialID,
		RevokedAt:    timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return mapDomainError(err), nil
	}
	return &gen.StatusResponse{Status: "revoked"}, nil
}

// VerifyKioskCredential verifies the authenticated kiosk credential (Kiosk).
func (s *Server) VerifyKioskCredential(ctx context.Context) (gen.VerifyKioskCredentialRes, error) {
	p, ok := kioskPrincipalFromCtx(ctx)
	if !ok {
		return errRes(http.StatusUnauthorized, "unauthorized"), nil
	}
	now := time.Now().UTC()
	if err := s.receptionCmd.Dispatch(ctx, &cmdv1.VerifyKioskCredential{
		PatientId:    p.PatientID,
		CredentialId: p.CredentialID,
		TokenHash:    p.TokenHash,
		VerifiedAt:   timestamppb.New(now),
	}); err != nil {
		return mapDomainError(err), nil
	}
	return &gen.KioskVerifyResponse{
		CredentialID: p.CredentialID,
		PatientID:    p.PatientID,
		VerifiedAt:   now.Format(time.RFC3339),
	}, nil
}

// KioskCheckIn checks the credential's patient into the queue (Kiosk).
func (s *Server) KioskCheckIn(ctx context.Context, req gen.OptKioskCheckInRequest) (gen.KioskCheckInRes, error) {
	p, ok := kioskPrincipalFromCtx(ctx)
	if !ok {
		return errRes(http.StatusUnauthorized, "unauthorized"), nil
	}
	now := time.Now().UTC()
	if err := s.receptionCmd.Dispatch(ctx, &cmdv1.VerifyKioskCredential{
		PatientId:    p.PatientID,
		CredentialId: p.CredentialID,
		TokenHash:    p.TokenHash,
		VerifiedAt:   timestamppb.New(now),
	}); err != nil {
		return mapDomainError(err), nil
	}
	reason := ""
	if req.Set && req.Value.ReasonForVisit.Set {
		reason = req.Value.ReasonForVisit.Value
	}
	eid := uuid.New().String()
	if err := s.receptionCmd.Dispatch(ctx, &cmdv1.CheckInPatient{
		EntryId:        eid,
		PatientId:      p.PatientID,
		ReasonForVisit: reason,
		CheckedInAt:    timestamppb.New(now),
	}); err != nil {
		return mapDomainError(err), nil
	}
	view, err := query.Execute[*qv1.QueueEntryView](ctx, s.receptionQuery, &qv1.GetQueueEntry{EntryId: eid})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapQueueEntry(view)
	return &resp, nil
}
