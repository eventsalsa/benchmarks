package httpapi

import "testing"

func TestNewAuthenticatorRejectsDuplicateTokens(t *testing.T) {
	_, err := NewAuthenticator([]TokenUser{
		{Token: "shared-token", PrincipalID: "11111111-1111-4111-8111-111111111111", Role: RoleCustomer},
		{Token: " shared-token ", PrincipalID: "ledger-reader-1", Role: RoleLedgerReader},
	})
	if err == nil {
		t.Fatal("NewAuthenticator accepted duplicate tokens")
	}
}
