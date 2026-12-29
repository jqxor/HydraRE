package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"hydrare/internal/agent"
	"hydrare/internal/agent/contract"
	"hydrare/internal/storage"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestSideQuestionUsesImmutableSnapshotIsIdempotentAndDoesNotSteerTask(t *testing.T) {
	s := testStore(t)
	task := runtimeTask(t, s, testProject(t, s))
	rt := NewRuntimeIntegration(s)
	defer rt.Close()
	db, e := storage.Open(filepath.Join(s.Root, "agent.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	state := contract.State{ID: "session_source", TaskID: task.ID, Phase: "streaming"}
	if e = db.Commit(&state, "model.started", nil); e != nil {
		t.Fatal(e)
	}
	req := contract.Request{System: "source-system", Messages: []contract.Message{{Role: "user", Text: "RAW-SYNTHETIC-KEY"}}, Tools: []contract.Tool{{Name: "historical_tool"}}}
	if e = db.SaveModelCall(storage.ModelCall{ID: "request_source", TaskID: task.ID, SessionID: state.ID, Operation: "turn", Status: "completed", StartedAt: now(), Request: &req}); e != nil {
		t.Fatal(e)
	}
	db.Close()
	ready := make(chan agent.Spec, 1)
	release := make(chan struct{})
	rt.questionRun = func(ctx context.Context, spec agent.Spec, cb agent.Callbacks) (string, error) {
		ready <- spec
		if e := cb.Message(agent.MessageObservation{ThreadID: spec.ThreadID, Text: "已保存部分回答"}); e != nil {
			return "", e
		}
		select {
		case <-release:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		cb.Usage(spec.ThreadID, agent.TokenUsage{Input: 8, Output: 2, Total: 10})
		return "独立回答", nil
	}
	q, e := rt.startSideQuestion(task.ID, "question-one", "缺什么证据？")
	if e != nil {
		t.Fatal(e)
	}
	spec := <-ready
	snapshotRaw, _ := json.Marshal(spec.Snapshot)
	if !spec.NoTools || spec.Snapshot == nil || spec.ThreadID == state.ID || spec.TaskID != task.ID || !strings.Contains(string(snapshotRaw), "RAW-SYNTHETIC-KEY") {
		t.Fatal("snapshot or separation lost", spec.ThreadID)
	}
	again, e := rt.startSideQuestion(task.ID, "question-one", "缺什么证据？")
	if e != nil || again.ID != q.ID {
		t.Fatal(again, e)
	}
	if _, e = rt.startSideQuestion(task.ID, "question-one", "不同问题"); e == nil {
		t.Fatal("conflicting receipt accepted")
	}
	if _, e = rt.startSideQuestion(task.ID, "question-two", "另一个问题"); e == nil {
		t.Fatal("concurrent question admitted")
	}
	close(release)
	rt.auxWG.Wait()
	var saved SideQuestion
	s.transaction(func(tx *sql.Tx) error { var e error; saved, e = get[SideQuestion](tx, "side_question", q.ID); return e })
	if saved.Status != "completed" || saved.Answer != "独立回答" || saved.Usage.Total != 10 || saved.SourceSessionID != state.ID {
		t.Fatal(saved)
	}
	original, _ := s.Task(task.ID)
	if original.Status != task.Status || len(original.Messages) != len(task.Messages) {
		t.Fatal("question modified main task", original.Status)
	}
	db, _ = storage.Open(filepath.Join(s.Root, "agent.sqlite"))
	defer db.Close()
	var pending int
	db.DB.QueryRow("SELECT count(*) FROM command_inbox WHERE session_id=?", state.ID).Scan(&pending)
	if pending != 0 {
		t.Fatal("side question entered main mailbox")
	}
}

func TestSideQuestionRunsNativeModelAndPersistsDiagnostics(t *testing.T) {
	s := testStore(t)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	defer model.Close()
	task := runtimeTaskWithProvider(t, s, testProject(t, s), model.URL, "chat_completions")
	rt := NewRuntimeIntegration(s)
	defer rt.Close()
	var captured agent.Spec
	rt.questionRun = func(ctx context.Context, spec agent.Spec, cb agent.Callbacks) (string, error) {
		captured = spec
		if e := cb.Message(agent.MessageObservation{ThreadID: spec.ThreadID, Text: "当前尚无已确认漏洞，缺少动态证据。"}); e != nil {
			return "", e
		}
		if e := cb.Usage(spec.ThreadID, agent.TokenUsage{Input: 20, Output: 5, Total: 25}); e != nil {
			return "", e
		}
		return "当前尚无已确认漏洞，缺少动态证据。", nil
	}
	q, e := rt.startSideQuestion(task.ID, "native-question", "任务现在有什么发现？")
	if e != nil {
		t.Fatal(e)
	}
	rt.auxWG.Wait()
	var saved SideQuestion
	s.transaction(func(tx *sql.Tx) error { var e error; saved, e = get[SideQuestion](tx, "side_question", q.ID); return e })
	if saved.Status != "completed" || !strings.Contains(saved.Answer, "缺少动态证据") || saved.Usage.Total != 25 {
		t.Fatal(saved)
	}
	if captured.ProviderBaseURL == "" || captured.ProviderToken == "" || captured.ProviderAPIFormat != "chat_completions" || !captured.NoTools {
		t.Fatalf("side question did not carry omp provider configuration: %+v", captured)
	}
}
func TestSideQuestionCancelAndRestartPreservePartialAnswer(t *testing.T) {
	s := testStore(t)
	task := runtimeTask(t, s, testProject(t, s))
	rt := NewRuntimeIntegration(s)
	ready := make(chan struct{})
	rt.questionRun = func(ctx context.Context, spec agent.Spec, cb agent.Callbacks) (string, error) {
		cb.Message(agent.MessageObservation{Text: "部分原文"})
		close(ready)
		<-ctx.Done()
		return "", ctx.Err()
	}
	q, e := rt.startSideQuestion(task.ID, "cancel-one", "解释进度")
	if e != nil {
		t.Fatal(e)
	}
	<-ready
	rt.Close()
	var saved SideQuestion
	s.transaction(func(tx *sql.Tx) error { var e error; saved, e = get[SideQuestion](tx, "side_question", q.ID); return e })
	if saved.Status != "interrupted" || saved.Answer != "部分原文" {
		t.Fatal(saved)
	}
	saved.Status = "running"
	s.transaction(func(tx *sql.Tx) error { return save(tx, "side_question", saved.ID, saved) })
	rt.recoverAuxiliary()
	s.transaction(func(tx *sql.Tx) error { var e error; saved, e = get[SideQuestion](tx, "side_question", q.ID); return e })
	if saved.Status != "interrupted" || saved.Answer != "部分原文" {
		t.Fatal("restart lost output", saved)
	}
}
