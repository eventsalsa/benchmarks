package deliveryhttp

import (
	"net/http"
	"strings"
)

// NewMux routes consultation paths to the consultation server and all other
// paths to the reception server (which also serves the shared health check).
func NewMux(reception, consultation http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isConsultationPath(r.URL.Path) {
			consultation.ServeHTTP(w, r)
			return
		}
		reception.ServeHTTP(w, r)
	})
}

func isConsultationPath(path string) bool {
	if path == "/consultations" || strings.HasPrefix(path, "/consultations/") {
		return true
	}
	if path == "/consultation-patients" || strings.HasPrefix(path, "/consultation-patients/") {
		return true
	}
	if path == "/follow-ups" || strings.HasPrefix(path, "/follow-ups/") {
		return true
	}
	if strings.HasPrefix(path, "/patients/") && (strings.HasSuffix(path, "/consultations") || strings.HasSuffix(path, "/follow-ups")) {
		return true
	}
	return false
}
