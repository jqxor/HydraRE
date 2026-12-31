package platform

import (
	"database/sql"
	"net/http"
	"strings"
)

// CapturePassthrough lists app domains whose TLS traffic must bypass the
// capture proxy because the app pins certificates in native code. Keeping the
// raw TLS tunnel intact lets the app keep working while all other in-scope
// domains remain decryptable.
func normalizeCapturePassthrough(hosts []string) ([]string, error) {
	if len(hosts) > 100 {
		return nil, bad("透传域名最多 100 项")
	}
	clean := []string{}
	seen := map[string]bool{}
	for _, raw := range hosts {
		host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
		if host == "" {
			continue
		}
		if len(host) > 253 || strings.ContainsAny(host, " \t\r\n/:@") {
			return nil, bad("透传域名格式无效")
		}
		body := host
		if strings.HasPrefix(host, "*.") {
			body = host[2:]
		} else if strings.Contains(host, "*") {
			return nil, bad("透传域名格式无效")
		}
		if body == "" || strings.HasPrefix(body, ".") || strings.HasSuffix(body, ".") || strings.Contains(body, "..") {
			return nil, bad("透传域名格式无效")
		}
		for _, label := range strings.Split(body, ".") {
			if label == "" || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
				return nil, bad("透传域名格式无效")
			}
			for _, c := range label {
				if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
					return nil, bad("透传域名格式无效")
				}
			}
		}
		if !seen[host] {
			seen[host] = true
			clean = append(clean, host)
		}
	}
	return clean, nil
}

func capturePassthroughMatches(host string, patterns []string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "" {
		return false
	}
	for _, raw := range patterns {
		pattern := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
		if strings.HasPrefix(pattern, "*.") {
			if strings.HasSuffix(host, "."+strings.TrimPrefix(pattern, "*.")) {
				return true
			}
		} else if host == pattern {
			return true
		}
	}
	return false
}

func (s *Store) SetProjectCapturePassthrough(projectID string, hosts []string) (Project, error) {
	clean, err := normalizeCapturePassthrough(hosts)
	if err != nil {
		return Project{}, err
	}
	var out Project
	err = s.transaction(func(tx *sql.Tx) error {
		var e error
		out, e = get[Project](tx, "project", projectID)
		if e != nil {
			return e
		}
		out.CapturePassthrough = clean
		out.UpdatedAt = now()
		return save(tx, "project", out.ID, out)
	})
	return out, err
}

func (s *Store) registerProjectPassthroughRoute(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/projects/{id}/capture-passthrough", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Hosts []string `json:"hosts"`
		}
		if !jsonBody(w, r, &body) {
			return
		}
		value, err := s.SetProjectCapturePassthrough(r.PathValue("id"), body.Hosts)
		respond(w, 200, value, err)
	})
}
