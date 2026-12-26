package rest

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

func bearerAuth(expectedToken string, next http.Handler) http.Handler {
	expected := []byte(expectedToken)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authz := r.Header.Get("Authorization")
		if !strings.HasPrefix(authz, "Bearer ") {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		got := []byte(strings.TrimPrefix(authz, "Bearer "))
		if len(expected) == 0 || subtle.ConstantTimeCompare(got, expected) != 1 {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}
