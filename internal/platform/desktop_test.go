package platform

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDesktopTokenHandlerExemptsInternalTaskRoutes(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := DesktopTokenHandler(next, "desktop-secret")

	// Task-scoped internal routes validate their own per-run bearer token.
	req := httptest.NewRequest(http.MethodPost, "/api/internal/work/device_status", nil)
	req.Header.Set("Authorization", "Bearer run-token")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("internal route should bypass desktop token gate, got %d", w.Code)
	}

	// Ordinary API routes still require the desktop session token.
	req = httptest.NewRequest(http.MethodGet, "/api/state", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("API route without desktop token = %d, want 401", w.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.Header.Set("X-HydraRe-Desktop-Token", "desktop-secret")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("API route with desktop token = %d, want 204", w.Code)
	}
}
