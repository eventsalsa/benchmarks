package http

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"

	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

// Principal is the authenticated caller identity and role set.
type Principal struct {
	Subject string
	Roles   []string
}

// HasAnyRole reports whether the principal holds at least one allowed role.
func (p Principal) HasAnyRole(allowed ...string) bool {
	for _, candidate := range allowed {
		for _, role := range p.Roles {
			if role == candidate {
				return true
			}
		}
	}
	return false
}

// Authenticator verifies bearer tokens and resolves their principal.
type Authenticator interface {
	Authenticate(token string) (Principal, bool)
}

// StaticTokenAuthenticator verifies opaque bearer tokens against SHA-256 token hashes.
type StaticTokenAuthenticator struct {
	tokenHashes map[[sha256.Size]byte]Principal
}

// NewStaticTokenAuthenticator creates a static bearer token verifier that only stores token hashes.
func NewStaticTokenAuthenticator(tokens map[string]Principal) *StaticTokenAuthenticator {
	hashes := make(map[[sha256.Size]byte]Principal, len(tokens))
	for token, principal := range tokens {
		hashes[sha256.Sum256([]byte(token))] = principal
	}
	return &StaticTokenAuthenticator{tokenHashes: hashes}
}

// Authenticate returns the principal bound to token using constant-time digest comparison.
func (a *StaticTokenAuthenticator) Authenticate(token string) (Principal, bool) {
	presented := sha256.Sum256([]byte(token))
	var (
		matched Principal
		found   bool
	)
	for candidate, principal := range a.tokenHashes {
		if subtle.ConstantTimeCompare(candidate[:], presented[:]) == 1 {
			matched = principal
			found = true
		}
	}
	return matched, found
}

var operationRoles = map[ogenapi.OperationName][]string{
	ogenapi.RegisterPatientOperation:        {"receptionist", "admin"},
	ogenapi.UpdatePatientContactOperation:   {"receptionist", "admin"},
	ogenapi.CheckInPatientOperation:         {"receptionist", "admin"},
	ogenapi.CallNextPatientOperation:        {"receptionist", "admin"},
	ogenapi.CancelCheckInOperation:          {"receptionist", "admin"},
	ogenapi.MarkNoShowOperation:             {"receptionist", "admin"},
	ogenapi.GetPatientSummaryOperation:      {"receptionist", "clinician", "admin"},
	ogenapi.ListQueueEntriesOperation:       {"receptionist", "clinician", "admin"},
	ogenapi.ErasePatientOperation:           {"admin"},
	ogenapi.IssueKioskTokenOperation:        {"admin"},
	ogenapi.RotateKioskTokenOperation:       {"admin"},
	ogenapi.PurgeKioskTokenOperation:        {"admin"},
	ogenapi.StartConsultationOperation:      {"clinician", "admin"},
	ogenapi.RecordClinicalNoteOperation:     {"clinician", "admin"},
	ogenapi.CompleteConsultationOperation:   {"clinician", "admin"},
	ogenapi.GetConsultationSummaryOperation: {"clinician", "admin"},
	ogenapi.ScheduleFollowUpOperation:       {"clinician", "admin"},
	ogenapi.GetFollowUpOperation:            {"clinician", "admin"},
	ogenapi.ErasePatientRecordsOperation:    {"admin"},
}

// SecurityHandler authenticates bearer tokens and enforces per-operation roles.
type SecurityHandler struct {
	Authenticator Authenticator
}

// HandleBearerAuth verifies the bearer token and enforces the operation's role allowlist.
func (s *SecurityHandler) HandleBearerAuth(
	ctx context.Context,
	operationName ogenapi.OperationName,
	t ogenapi.BearerAuth,
) (context.Context, error) {
	token := strings.TrimSpace(t.Token)
	if token == "" {
		return ctx, newStatusError(http.StatusUnauthorized, "unauthorized", "missing bearer token")
	}
	principal, ok := s.Authenticator.Authenticate(token)
	if !ok {
		return ctx, newStatusError(http.StatusUnauthorized, "unauthorized", "invalid bearer token")
	}
	allowed, ok := operationRoles[operationName]
	if !ok || len(allowed) == 0 {
		return ctx, newStatusError(http.StatusForbidden, "forbidden", "operation is not configured for authorization")
	}
	if !principal.HasAnyRole(allowed...) {
		return ctx, newStatusError(http.StatusForbidden, "forbidden", "caller role is not allowed for this operation")
	}
	return ctx, nil
}
