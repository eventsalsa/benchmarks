package shared

import (
	"errors"
	"testing"
)

func TestStaffAuthFailClosed(t *testing.T) {
	hashedReceptionist := HashStaffToken("receptionist-token")
	hashedAdmin := HashStaffToken("admin-token")
	auth := NewStaffAuth(map[string]Role{
		hashedReceptionist: RoleReceptionist,
		hashedAdmin:        RoleReceptionAdmin,
	}, map[string]Role{
		"registerPatient": RoleReceptionist,
	})

	if err := auth.Authorize("receptionist-token", "registerPatient"); err != nil {
		t.Fatalf("expected authorized receptionist: %v", err)
	}
	if err := auth.Authorize("admin-token", "registerPatient"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("wrong role error = %v, want forbidden", err)
	}
	if err := auth.Authorize("receptionist-token", "unmappedOperation"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("unmapped operation error = %v, want forbidden", err)
	}
	if err := auth.Authorize("", "registerPatient"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("missing token error = %v, want unauthorized", err)
	}
	if err := auth.Authorize("unknown-token", "registerPatient"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("unknown token error = %v, want unauthorized", err)
	}
	role, err := auth.RoleForToken("admin-token")
	if err != nil || role != RoleReceptionAdmin {
		t.Fatalf("RoleForToken = %q, %v", role, err)
	}
}

func TestParseRole(t *testing.T) {
	for _, raw := range []string{"Receptionist", "ReceptionAdmin", "PrivacyOfficer", "Clinician"} {
		role, err := ParseRole(raw)
		if err != nil || string(role) != raw {
			t.Fatalf("ParseRole(%q) = %q, %v", raw, role, err)
		}
	}
	for _, raw := range []string{"", "Nurse", "receptionist"} {
		if _, err := ParseRole(raw); err == nil {
			t.Fatalf("ParseRole(%q) accepted unknown role", raw)
		}
	}
}
