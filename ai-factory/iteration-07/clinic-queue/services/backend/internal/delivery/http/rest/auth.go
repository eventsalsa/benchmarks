package rest

import (
	"net/http"
	"strings"
	"time"
)

func (s *Server) requireRole(role string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if header == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		fields := strings.Fields(header)
		if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		claims, err := VerifyToken(s.authSecret, fields[1], time.Now())
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		principal := Principal{Subject: claims.Subject, Role: claims.Role}
		if principal.Role != role {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		next(w, r.WithContext(withPrincipal(r.Context(), principal)))
	})
}
