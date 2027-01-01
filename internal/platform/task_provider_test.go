package platform

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"
)

func addBackupProvider(t *testing.T, s *Store, enabled bool, token string) RuntimeItem {
	t.Helper()
	item, err := s.SaveRuntime("providers", RuntimeInput{
		RuntimeItem: RuntimeItem{ID: "backup", Name: "备用 Provider", Enabled: enabled, BaseURL: unreachableProviderURL, APIFormat: "chat_completions", Model: "backup-model"},
		Token:       token,
	})
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func TestSwitchTaskProviderUpdatesAllRuntimeBundles(t *testing.T) {
	s := testStore(t)
	task := runtimeTask(t, s, testProject(t, s))
	addBackupProvider(t, s, true, "backup-secret")
	original := task.Runtime.Provider
	mutateTask(t, s, task.ID, func(t *Task) {
		t.Module = "both"
		t.ClientRuntime = &RuntimeBundle{Selection: ExecutionSelection{ProviderID: "test", AgentID: "client-lead", Network: true}, Provider: original}
		t.ValidationRuntime = &RuntimeBundle{Selection: ExecutionSelection{ProviderID: "test", AgentID: "dynamic-validator", Network: true}, Provider: original}
	})
	updated, changed, err := s.switchTaskProvider(task.ID, "backup")
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("provider change was not reported")
	}
	for name, bundle := range map[string]*RuntimeBundle{"runtime": updated.Runtime, "client": updated.ClientRuntime, "validation": updated.ValidationRuntime} {
		if bundle == nil {
			t.Fatalf("%s bundle missing", name)
		}
		if bundle.Selection.ProviderID != "backup" || bundle.Provider.ID != "backup" || bundle.Provider.Name != "备用 Provider" || bundle.Provider.Model != "backup-model" {
			t.Fatalf("%s bundle not updated: %+v", name, bundle)
		}
	}
	found := false
	for _, event := range updated.Events {
		if event.Kind == "runtime_config" && event.Message != "" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("provider switch event missing")
	}
	if _, _, err = s.switchTaskProvider(task.ID, "missing"); err == nil {
		t.Fatal("missing provider accepted")
	}
	addBackupProvider(t, s, false, "")
	if _, _, err = s.switchTaskProvider(task.ID, "backup"); err == nil {
		t.Fatal("disabled/uncredentialed provider accepted")
	}
}

func TestTaskProviderRouteRestartsRunningWorkerWithNewProvider(t *testing.T) {
	s := testStore(t)
	task := runtimeTask(t, s, testProject(t, s))
	addBackupProvider(t, s, true, "backup-secret")
	mutateTask(t, s, task.ID, func(t *Task) {
		t.Status = "running"
	})
	if err := s.transaction(func(tx *sql.Tx) error {
		return save(tx, moduleQueueKind, task.ID+"_backend", QueueEntry{ID: task.ID + "_backend", ProjectID: task.ProjectID, TaskID: task.ID, Module: "backend", Status: "running", RetryCount: 3, CreatedAt: now(), UpdatedAt: now()})
	}); err != nil {
		t.Fatal(err)
	}
	rt := NewRuntimeIntegration(s, "fake")
	defer rt.Close()
	mux := http.NewServeMux()
	rt.registerTaskProviderRoute(mux)
	var cancelled atomic.Bool
	done := make(chan struct{})
	close(done)
	rt.store.runtimeActive = map[string]runtimeReservation{"running-generation": {TaskID: task.ID}}
	rt.workers = map[string]runtimeWorker{"running-generation": {cancel: func() { cancelled.Store(true) }, done: done}}
	w := call(mux, "PUT", "/api/tasks/"+task.ID+"/provider", `{"provider_id":"backup"}`)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var updated Task
	if err := json.Unmarshal(w.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Runtime == nil || updated.Runtime.Provider.ID != "backup" || updated.Runtime.Selection.ProviderID != "backup" {
		t.Fatalf("provider snapshot not updated: %+v", updated.Runtime)
	}
	if !cancelled.Load() {
		t.Fatal("running worker was not canceled for provider restart")
	}
	var entry QueueEntry
	if err := s.transaction(func(tx *sql.Tx) error {
		var e error
		entry, e = get[QueueEntry](tx, moduleQueueKind, task.ID+"_backend")
		return e
	}); err != nil {
		t.Fatal(err)
	}
	if entry.RetryCount != -1 {
		t.Fatalf("running retry backoff was not reset for the new provider: %+v", entry)
	}
}
