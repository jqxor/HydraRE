package main

import (
	"hydrare/internal/host"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExistingWorkbenchRequiresMatchingApplicationAndData(t *testing.T) {
	root := t.TempDir()
	application, id := "hydrare", host.DataIdentity(root)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"status": "ok", "application": application, "data_id": id})
	}))
	defer server.Close()
	addr := strings.TrimPrefix(server.URL, "http://")
	if !existingWorkbench(addr, root) {
		t.Fatal("running HydraRe instance not recognized")
	}
	application = "other"
	if existingWorkbench(addr, root) {
		t.Fatal("unrelated service recognized as HydraRe")
	}
	application = "hydrare"
	id = "other-data"
	if existingWorkbench(addr, root) {
		t.Fatal("different data directory reused")
	}
	for _, addr := range []string{"evil.example:39190", "192.0.2.1:80"} {
		if _, e := workbenchURL(addr); e == nil {
			t.Fatal("non-local browser target accepted")
		}
	}
}
