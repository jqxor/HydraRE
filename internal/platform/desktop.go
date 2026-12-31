package platform

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// DesktopTokenHandler protects the loopback API when the workbench runs inside
// a desktop shell. The shell injects the header for every request; the static
// SPA and the unauthenticated health probe remain reachable so the shell can
// display a startup error without a token.
func DesktopTokenHandler(next http.Handler, token string) http.Handler {
	token = strings.TrimSpace(token)
	if token == "" {
		return next
	}
	expected := []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		// Task-scoped MCP/intel endpoints under /api/internal/ carry their own
		// per-run bearer token (checked by requestIntelSession). OMP's
		// mcp-hydrare_intel bridge only sends that token, not the desktop
		// session header, so they must bypass the desktop-token gate.
		if strings.HasPrefix(r.URL.Path, "/api/internal/") {
			next.ServeHTTP(w, r)
			return
		}
		supplied := r.Header.Get("X-HydraRe-Desktop-Token")
		if supplied == "" {
			supplied = r.URL.Query().Get("desktop_token")
		}
		if subtle.ConstantTimeCompare([]byte(supplied), expected) != 1 {
			w.Header().Set("content-type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"桌面会话令牌无效"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RegisterUpdateUnavailable keeps the desktop update panel honest when the Go
// updater is disabled in shell mode. The Electron shell owns app updates.
func RegisterUpdateUnavailable(mux *http.ServeMux) {
	status := func() UpdateStatus {
		_, valid := parseSemverTag(AppVersion)
		return UpdateStatus{
			CurrentVersion:    AppVersion,
			IsDev:             !valid,
			InstallMode:       "desktop",
			CanApply:          false,
			CannotApplyReason: "桌面版由安装包更新；请在 HydraRe Desktop 的设置或安装包中检查新版本",
			Job:               UpdateJob{Phase: "idle"},
		}
	}
	mux.HandleFunc("GET /api/system/update", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, status())
	})
	mux.HandleFunc("POST /api/system/update/check", func(w http.ResponseWriter, r *http.Request) {
		if !emptyBody(w, r) {
			return
		}
		reply(w, 200, status())
	})
	mux.HandleFunc("POST /api/system/update/apply", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 409, nil, bad("桌面版请通过安装包更新"))
	})
}
