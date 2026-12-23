package deliveryhttp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewMuxRoutesFollowUpPathsToConsultation(t *testing.T) {
	reception := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	consultation := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux := NewMux(reception, consultation)

	cases := []struct {
		path string
		want int
	}{
		{"/follow-ups", http.StatusNoContent},
		{"/follow-ups/f-1", http.StatusNoContent},
		{"/patients/p-1/follow-ups", http.StatusNoContent},
		{"/patients/p-1/consultations", http.StatusNoContent},
		{"/patients/p-1", http.StatusTeapot},
		{"/queue", http.StatusTeapot},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}
