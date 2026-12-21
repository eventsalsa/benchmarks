//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/delivery/http/rest"
)

func TestKioskTokenLifecycleDeleteKeysWithoutTombstone(t *testing.T) {
	ctx := context.Background()
	kioskID := newID("kiosk")

	issue := func(wantStatus int) map[string]any {
		t.Helper()
		resp := callAPI(t, http.MethodPost, "/v1/kiosk-tokens", rest.RoleReceptionist, "", fmt.Sprintf(`{"kiosk_id":%q}`, kioskID))
		body := expectStatus(t, resp, wantStatus)
		var payload map[string]any
		if err := json.Unmarshal([]byte(body), &payload); err != nil {
			t.Fatalf("decode kiosk issue response %q: %v", body, err)
		}
		return payload
	}

	issued := issue(http.StatusOK)
	token1, _ := issued["token"].(string)
	version1, _ := issued["key_version"].(float64)
	if token1 == "" || int(version1) != 1 || issued["kiosk_id"] != kioskID {
		t.Fatalf("unexpected issue response: %+v", issued)
	}

	countKeys := func(query string, args ...any) int {
		t.Helper()
		var count int
		if err := testPool.QueryRow(ctx, query, args...).Scan(&count); err != nil {
			t.Fatalf("count query failed: %v", err)
		}
		return count
	}

	if got := countKeys(`SELECT COUNT(*) FROM infrastructure.encryption_keys WHERE scope = 'kiosk_token' AND scope_id = $1`, kioskID); got != 1 {
		t.Fatalf("kiosk key rows after issue = %d, want 1", got)
	}
	if got := countKeys(`SELECT COUNT(*) FROM infrastructure.encryption_keys_tombstones WHERE scope = 'kiosk_token' AND scope_id = $1`, kioskID); got != 0 {
		t.Fatalf("kiosk tombstones after issue = %d, want 0", got)
	}
	if got := countKeys(`SELECT COUNT(*) FROM reception.kiosk_tokens WHERE kiosk_id = $1`, kioskID); got != 1 {
		t.Fatalf("kiosk token rows after issue = %d, want 1", got)
	}

	getToken := func(wantStatus int) map[string]any {
		t.Helper()
		resp := callAPI(t, http.MethodGet, "/v1/kiosk-tokens/"+kioskID, rest.RoleReceptionist, "", "")
		body := expectStatus(t, resp, wantStatus)
		var payload map[string]any
		if err := json.Unmarshal([]byte(body), &payload); err != nil {
			t.Fatalf("decode kiosk get response %q: %v", body, err)
		}
		return payload
	}
	if got := getToken(http.StatusOK); got["token"] != token1 || int(got["key_version"].(float64)) != 1 {
		t.Fatalf("unexpected get after issue: %+v", got)
	}

	rotateResp := callAPI(t, http.MethodPost, "/v1/kiosk-tokens/"+kioskID+"/rotate", rest.RoleReceptionist, "", "{}")
	rotateBody := expectStatus(t, rotateResp, http.StatusOK)
	var rotated map[string]any
	if err := json.Unmarshal([]byte(rotateBody), &rotated); err != nil {
		t.Fatalf("decode kiosk rotate response %q: %v", rotateBody, err)
	}
	token2, _ := rotated["token"].(string)
	if token2 == "" || token2 == token1 || int(rotated["key_version"].(float64)) != 2 {
		t.Fatalf("unexpected rotate response: %+v", rotated)
	}
	if got := getToken(http.StatusOK); got["token"] != token2 || int(got["key_version"].(float64)) != 2 {
		t.Fatalf("unexpected get after rotate: %+v", got)
	}
	if got := countKeys(`SELECT COUNT(*) FROM infrastructure.encryption_keys WHERE scope = 'kiosk_token' AND scope_id = $1`, kioskID); got != 2 {
		t.Fatalf("kiosk key rows after rotate = %d, want 2", got)
	}
	if got := countKeys(`SELECT COUNT(*) FROM infrastructure.encryption_keys WHERE scope = 'kiosk_token' AND scope_id = $1 AND revoked_at IS NULL`, kioskID); got != 1 {
		t.Fatalf("kiosk active key rows after rotate = %d, want 1", got)
	}
	if got := countKeys(`SELECT COUNT(*) FROM infrastructure.encryption_keys_tombstones WHERE scope = 'kiosk_token' AND scope_id = $1`, kioskID); got != 0 {
		t.Fatalf("kiosk tombstones after rotate = %d, want 0", got)
	}

	revokeResp := callAPI(t, http.MethodDelete, "/v1/kiosk-tokens/"+kioskID, rest.RoleReceptionist, "", "{}")
	revokeBody := expectStatus(t, revokeResp, http.StatusOK)
	var revoked map[string]any
	if err := json.Unmarshal([]byte(revokeBody), &revoked); err != nil {
		t.Fatalf("decode kiosk revoke response %q: %v", revokeBody, err)
	}
	if revoked["revoked"] != true || revoked["kiosk_id"] != kioskID {
		t.Fatalf("unexpected revoke response: %+v", revoked)
	}
	if got := countKeys(`SELECT COUNT(*) FROM infrastructure.encryption_keys WHERE scope = 'kiosk_token' AND scope_id = $1`, kioskID); got != 0 {
		t.Fatalf("kiosk key rows after revoke = %d, want 0", got)
	}
	if got := countKeys(`SELECT COUNT(*) FROM infrastructure.encryption_keys_tombstones WHERE scope = 'kiosk_token' AND scope_id = $1`, kioskID); got != 0 {
		t.Fatalf("kiosk tombstones after revoke = %d, want 0", got)
	}
	if got := countKeys(`SELECT COUNT(*) FROM reception.kiosk_tokens WHERE kiosk_id = $1`, kioskID); got != 0 {
		t.Fatalf("kiosk token rows after revoke = %d, want 0", got)
	}
	requireErrorBody(t, callAPI(t, http.MethodGet, "/v1/kiosk-tokens/"+kioskID, rest.RoleReceptionist, "", ""), http.StatusNotFound, "not_found")
	requireErrorBody(t, callAPI(t, http.MethodPost, "/v1/kiosk-tokens/"+kioskID+"/rotate", rest.RoleReceptionist, "", "{}"), http.StatusNotFound, "not_found")
	requireErrorBody(t, callAPI(t, http.MethodDelete, "/v1/kiosk-tokens/"+kioskID, rest.RoleReceptionist, "", "{}"), http.StatusNotFound, "not_found")

	reissued := issue(http.StatusOK)
	token3, _ := reissued["token"].(string)
	if token3 == "" || token3 == token2 {
		t.Fatalf("unexpected re-issue response: %+v", reissued)
	}
	if got := countKeys(`SELECT COUNT(*) FROM infrastructure.encryption_keys WHERE scope = 'kiosk_token' AND scope_id = $1 AND revoked_at IS NULL`, kioskID); got != 1 {
		t.Fatalf("kiosk active keys after re-issue = %d, want 1", got)
	}
	if got := countKeys(`SELECT COUNT(*) FROM infrastructure.encryption_keys_tombstones WHERE scope = 'kiosk_token' AND scope_id = $1`, kioskID); got != 0 {
		t.Fatalf("kiosk tombstones after re-issue = %d, want 0", got)
	}
	if got := getToken(http.StatusOK); got["token"] != token3 || got["kiosk_id"] != kioskID {
		t.Fatalf("unexpected get after re-issue: %+v", got)
	}

	issue(http.StatusConflict)
	requireErrorBody(t, callAPI(t, http.MethodPost, "/v1/kiosk-tokens", rest.RoleReceptionist, "", `{"kiosk_id":"   "}`), http.StatusBadRequest, "invalid_request")
}
