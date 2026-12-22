//go:build integration

package integration_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"

	"eventsalsa.dev/choreo"

	deliveryhttp "treasury-ledger/backend/internal/delivery/http"
)

func testAuthTokens() map[string]deliveryhttp.Principal {
	return map[string]deliveryhttp.Principal{
		tokenEmployee:    {ID: userEmp1, Role: deliveryhttp.RoleEmployee},
		tokenManager:     {ID: userMgr1, Role: deliveryhttp.RoleManager},
		tokenManagerEmp1: {ID: userEmp1, Role: deliveryhttp.RoleManager},
		tokenFinanceOps:  {ID: userFin1, Role: deliveryhttp.RoleFinanceOps},
	}
}

func actorForToken(token string) string {
	switch token {
	case tokenEmployee:
		return "Employee"
	case tokenManager, tokenManagerEmp1:
		return "Manager"
	case tokenFinanceOps:
		return "FinanceOps"
	default:
		return ""
	}
}

func signBankWebhook(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func flowContext(flowKey string) context.Context {
	return choreo.WithFlowKey(context.Background(), flowKey)
}
