package shared

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

var (
	ErrUnauthorized = errors.New("delivery: unauthorized")
	ErrForbidden    = errors.New("delivery: forbidden")
)

type Role string

const (
	RoleReceptionist   Role = "Receptionist"
	RoleReceptionAdmin Role = "ReceptionAdmin"
	RolePrivacyOfficer Role = "PrivacyOfficer"
	RoleClinician      Role = "Clinician"
)

func ParseRole(raw string) (Role, error) {
	role := Role(raw)
	switch role {
	case RoleReceptionist, RoleReceptionAdmin, RolePrivacyOfficer, RoleClinician:
		return role, nil
	default:
		return "", fmt.Errorf("unknown staff role %q", raw)
	}
}

type StaffAuth struct {
	tokenRoles     map[string]Role
	operationRoles map[string]Role
}

func HashStaffToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func NewStaffAuth(tokenRoles map[string]Role, operationRoles map[string]Role) *StaffAuth {
	tokens := make(map[string]Role, len(tokenRoles))
	for hash, role := range tokenRoles {
		tokens[hash] = role
	}
	ops := make(map[string]Role, len(operationRoles))
	for operation, role := range operationRoles {
		ops[operation] = role
	}
	return &StaffAuth{tokenRoles: tokens, operationRoles: ops}
}

func (a *StaffAuth) Authorize(token, operation string) error {
	role, err := a.RoleForToken(token)
	if err != nil {
		return err
	}
	required, ok := a.operationRoles[operation]
	if !ok || required != role {
		return ErrForbidden
	}
	return nil
}

// RoleForToken resolves the staff role bound to a bearer token.
func (a *StaffAuth) RoleForToken(token string) (Role, error) {
	if token == "" {
		return "", ErrUnauthorized
	}
	role, ok := a.tokenRoles[HashStaffToken(token)]
	if !ok {
		return "", ErrUnauthorized
	}
	return role, nil
}
