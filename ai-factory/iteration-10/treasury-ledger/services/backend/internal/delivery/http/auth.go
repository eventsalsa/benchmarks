package httpdelivery

import (
	"context"
	"crypto/subtle"
	"errors"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/delivery/http/openapi"
)

type Role string

const (
	RoleTreasuryOperator  Role = "treasury_operator"
	RoleFinanceController Role = "finance_controller"
	RoleComplianceOfficer Role = "compliance_officer"
	RoleAuditor           Role = "auditor"
)

var (
	ErrUnauthenticated = errors.New("unauthenticated")
	ErrForbidden       = errors.New("forbidden")
)

type principalKey struct{}

type Principal struct {
	Subject string
	Roles   map[Role]bool
}

func (p Principal) HasAny(allowed ...Role) bool {
	for _, r := range allowed {
		if p.Roles[r] {
			return true
		}
	}
	return false
}

// operationRoles is a fail-closed map from every generated ogen operation to its permitted roles.
var operationRoles = map[openapi.OperationName][]Role{
	openapi.InitiateTransferOperation:            {RoleTreasuryOperator},
	openapi.CancelTransferOperation:              {RoleTreasuryOperator},
	openapi.EraseTransferBankingDetailsOperation: {RoleTreasuryOperator},
	openapi.GetTransferOperation:                 {RoleTreasuryOperator, RoleFinanceController, RoleAuditor},
	openapi.ListTransfersOperation:               {RoleTreasuryOperator, RoleFinanceController, RoleAuditor},
	openapi.GetTransferAuditLogOperation:         {RoleTreasuryOperator, RoleFinanceController, RoleAuditor},
	openapi.GetAccountBalancesOperation:          {RoleTreasuryOperator, RoleFinanceController, RoleComplianceOfficer, RoleAuditor},
	openapi.ListJournalEntriesOperation:          {RoleTreasuryOperator, RoleFinanceController, RoleComplianceOfficer, RoleAuditor},
	openapi.ReverseJournalEntryOperation:         {RoleFinanceController},
	openapi.ListComplianceReviewsOperation:       {RoleTreasuryOperator, RoleFinanceController, RoleComplianceOfficer, RoleAuditor},
	openapi.CompleteComplianceReviewOperation:    {RoleComplianceOfficer},
}

type TokenRecord struct {
	Token   string
	Subject string
	Roles   []Role
}

type SecurityHandler struct {
	tokens []TokenRecord
}

func NewSecurityHandler(tokens []TokenRecord) *SecurityHandler {
	return &SecurityHandler{tokens: tokens}
}

func (s *SecurityHandler) HandleBearerAuth(ctx context.Context, operationName openapi.OperationName, t openapi.BearerAuth) (context.Context, error) {
	presented := []byte(t.Token)
	var matched *TokenRecord
	for i := range s.tokens {
		if subtle.ConstantTimeCompare(presented, []byte(s.tokens[i].Token)) == 1 {
			matched = &s.tokens[i]
		}
	}
	if matched == nil {
		return nil, ErrUnauthenticated
	}

	roleSet := make(map[Role]bool, len(matched.Roles))
	for _, r := range matched.Roles {
		roleSet[r] = true
	}
	p := Principal{Subject: matched.Subject, Roles: roleSet}

	allowed, ok := operationRoles[operationName]
	if !ok || !p.HasAny(allowed...) {
		return nil, ErrForbidden
	}

	return context.WithValue(ctx, principalKey{}, p), nil
}
