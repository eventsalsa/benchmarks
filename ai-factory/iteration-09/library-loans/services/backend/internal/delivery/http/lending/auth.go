package lendinghttp

import (
	"context"
	"errors"
	"fmt"

	"example.com/library-lending/backend/internal/delivery/http/lending/ogen"
)

const (
	ScopeRead  = "lending:read"
	ScopeWrite = "lending:write"
)

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
)

type authenticator struct {
	tokens map[string]map[string]struct{}
}

func newAuthenticator(tokens map[string][]string) (*authenticator, error) {
	normalized := make(map[string]map[string]struct{}, len(tokens))
	for token, scopes := range tokens {
		if token == "" {
			return nil, fmt.Errorf("lending api token must not be empty")
		}
		set := make(map[string]struct{}, len(scopes))
		for _, scope := range scopes {
			if scope != ScopeRead && scope != ScopeWrite {
				return nil, fmt.Errorf("unknown lending api scope %q", scope)
			}
			set[scope] = struct{}{}
		}
		normalized[token] = set
	}
	return &authenticator{tokens: normalized}, nil
}

func (a *authenticator) HandleBearerAuth(ctx context.Context, operationName ogen.OperationName, credentials ogen.BearerAuth) (context.Context, error) {
	scopes, ok := a.tokens[credentials.Token]
	if !ok || credentials.Token == "" {
		return ctx, ErrUnauthorized
	}
	required := requiredScope(operationName)
	if required == "" {
		return ctx, ErrForbidden
	}
	if _, ok := scopes[required]; !ok {
		return ctx, ErrForbidden
	}
	return ctx, nil
}

func requiredScope(operationName ogen.OperationName) string {
	switch operationName {
	case ogen.FindPatronsByEmailOperation,
		ogen.GetCopyOperation,
		ogen.GetLateFeeOperation,
		ogen.GetLoanOperation,
		ogen.GetPatronOperation,
		ogen.ListReturnAuditsOperation:
		return ScopeRead
	case ogen.AddCopyOperation,
		ogen.CheckOutLoanOperation,
		ogen.ClearPatronSuspensionOperation,
		ogen.ErasePatronContactOperation,
		ogen.RegisterPatronOperation,
		ogen.ReturnLoanOperation,
		ogen.UpdatePatronContactOperation:
		return ScopeWrite
	default:
		return ""
	}
}
