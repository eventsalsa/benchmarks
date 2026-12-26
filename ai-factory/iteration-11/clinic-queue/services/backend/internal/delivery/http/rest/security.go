package rest

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/query"

	receptionqueries "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/http/rest/gen"
)

// Role identifies an authenticated caller role at the HTTP edge.
type Role string

const (
	RoleReceptionist          Role = "receptionist"
	RoleClinician             Role = "clinician"
	RoleDataProtectionOfficer Role = "dpo"
	RoleKiosk                 Role = "kiosk"
)

// StaffTokens holds configured bearer tokens mapped to staff roles.
type StaffTokens struct {
	Receptionist string
	Clinician    string
	DPO          string
}

type (
	roleCtxKey      struct{}
	kioskCredCtxKey struct{}
)

// KioskPrincipal carries validated kiosk credential metadata for kiosk endpoints.
type KioskPrincipal struct {
	CredentialID string
	PatientID    string
	TokenHash    string
}

func withRole(ctx context.Context, r Role) context.Context {
	return context.WithValue(ctx, roleCtxKey{}, r)
}

func withKioskPrincipal(ctx context.Context, p KioskPrincipal) context.Context {
	return context.WithValue(ctx, kioskCredCtxKey{}, p)
}

func kioskPrincipalFromCtx(ctx context.Context) (KioskPrincipal, bool) {
	p, ok := ctx.Value(kioskCredCtxKey{}).(KioskPrincipal)
	return p, ok
}

// Sentinel auth errors unwrapped cleanly by our custom ogen ErrorHandler.
var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
)

// operationRoles defines fail-closed role authorization for every staff operation.
var operationRoles = map[gen.OperationName]Role{
	gen.RegisterPatientOperation:             RoleReceptionist,
	gen.GetPatientOperation:                  RoleReceptionist,
	gen.IssueKioskCredentialOperation:        RoleReceptionist,
	gen.RevokeKioskCredentialOperation:       RoleReceptionist,
	gen.CheckInPatientOperation:              RoleReceptionist,
	gen.CallNextPatientOperation:             RoleReceptionist,
	gen.ListQueueEntriesOperation:            RoleReceptionist,
	gen.GetQueueEntryOperation:               RoleReceptionist,
	gen.CancelQueueEntryOperation:            RoleReceptionist,
	gen.MarkNoShowOperation:                  RoleReceptionist,
	gen.ListConsultationsOperation:           RoleClinician,
	gen.GetConsultationOperation:             RoleClinician,
	gen.StartConsultationOperation:           RoleClinician,
	gen.RecordConsultationNotesOperation:     RoleClinician,
	gen.CompleteConsultationOperation:        RoleClinician,
	gen.ErasePatientDataOperation:            RoleDataProtectionOfficer,
	gen.DpoGetPatientOperation:               RoleDataProtectionOfficer,
	gen.DpoListPatientConsultationsOperation: RoleDataProtectionOfficer,
}

func hashKioskToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func matchToken(provided, expected string) bool {
	if expected == "" || provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

// SecurityHandler enforces fail-closed authentication and role separation before command/query dispatch.
type SecurityHandler struct {
	tokens    StaffTokens
	reception *query.Bus
}

// NewSecurityHandler constructs SecurityHandler.
func NewSecurityHandler(tokens StaffTokens, receptionQBus *query.Bus) *SecurityHandler {
	return &SecurityHandler{tokens: tokens, reception: receptionQBus}
}

// HandleBearerAuth authenticates staff bearer tokens and enforces per-operation roles.
func (h *SecurityHandler) HandleBearerAuth(ctx context.Context, op gen.OperationName, t gen.BearerAuth) (context.Context, error) {
	var caller Role
	switch {
	case matchToken(t.Token, h.tokens.Receptionist):
		caller = RoleReceptionist
	case matchToken(t.Token, h.tokens.Clinician):
		caller = RoleClinician
	case matchToken(t.Token, h.tokens.DPO):
		caller = RoleDataProtectionOfficer
	default:
		return ctx, ErrUnauthorized
	}

	required, ok := operationRoles[op]
	if !ok {
		return ctx, fmt.Errorf("%w: unknown operation", ErrForbidden)
	}
	if caller != required {
		return ctx, ErrForbidden
	}
	return withRole(ctx, caller), nil
}

// HandleKioskAuth validates opaque kiosk bearer tokens via hashed lookup against reception.kiosk_credentials.
func (h *SecurityHandler) HandleKioskAuth(ctx context.Context, _ gen.OperationName, t gen.KioskAuth) (context.Context, error) {
	if t.Token == "" {
		return ctx, ErrUnauthorized
	}
	tokenHash := hashKioskToken(t.Token)
	view, err := query.Execute[*receptionqueries.KioskCredentialView](ctx, h.reception, &receptionqueries.LookupKioskCredential{
		TokenHash: tokenHash,
	})
	if err != nil {
		return ctx, ErrUnauthorized
	}
	if view.GetStatus() != "active" {
		return ctx, ErrUnauthorized
	}
	ctx = withRole(ctx, RoleKiosk)
	return withKioskPrincipal(ctx, KioskPrincipal{
		CredentialID: view.GetCredentialId(),
		PatientID:    view.GetPatientId(),
		TokenHash:    tokenHash,
	}), nil
}
