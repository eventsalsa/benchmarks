//go:build integration

package integration_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

type mockProvider struct {
	server      *httptest.Server
	mu          sync.Mutex
	submissions []providerSubmission
	status      int
}

type providerSubmission struct {
	Body    []byte
	Headers http.Header
}

func newMockProvider(t *testing.T) *mockProvider {
	t.Helper()
	m := &mockProvider{status: http.StatusAccepted}
	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/transfers" {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		m.submissions = append(m.submissions, providerSubmission{Body: body, Headers: r.Header.Clone()})
		status := m.status
		m.mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockProvider) setStatus(status int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status = status
}

func (m *mockProvider) submissionsSnapshot() []providerSubmission {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]providerSubmission, len(m.submissions))
	copy(out, m.submissions)
	return out
}

type mockNotifier struct {
	server        *httptest.Server
	mu            sync.Mutex
	notifications []notifierCall
	status        int
}

type notifierCall struct {
	Body    []byte
	Headers http.Header
}

func newMockNotifier(t *testing.T) *mockNotifier {
	t.Helper()
	m := &mockNotifier{status: http.StatusNoContent}
	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/notifications" {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		m.notifications = append(m.notifications, notifierCall{Body: body, Headers: r.Header.Clone()})
		status := m.status
		m.mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockNotifier) setStatus(status int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status = status
}

func (m *mockNotifier) notificationsSnapshot() []notifierCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]notifierCall, len(m.notifications))
	copy(out, m.notifications)
	return out
}
