package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"testing"
)

// A held fake session exercises human confirmation/cancellation without any ADB
// or application traffic. APK installation itself is covered by Lab tests.
func fakeAwaitingLogin(t *testing.T, rt *RuntimeIntegration, task Task, status string) *taskDeviceSession {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	session := &taskDeviceSession{rt: rt, task: task, run: RuntimeRun{ID: "login-test"}, ctx: ctx, cancel: cancel, done: make(chan struct{})}
	mutateTask(t, rt.store, task.ID, func(t *Task) {
		t.Login = &TaskLoginPreparation{Mode: "install", Status: status, RunID: "login-test", SessionState: "not_provided", CredentialIDs: []string{}}
	})
	rt.deviceSessionMu.Lock()
	if rt.deviceSessions == nil {
		rt.deviceSessions = map[string]*taskDeviceSession{}
	}
	rt.deviceSessions[task.ID] = session
	rt.deviceSessionMu.Unlock()
	go func() { <-ctx.Done(); session.finish() }()
	return session
}

func TestHumanLoginConfirmAndCancelLifecycle(t *testing.T) {
	for _, mode := range []string{"confirm", "skip"} {
		t.Run(mode, func(t *testing.T) {
			s := testStore(t)
			task := runtimeTask(t, s, testProject(t, s))
			rt := NewRuntimeIntegration(s, "fake")
			defer rt.Close()
			mux := http.NewServeMux()
			rt.RegisterIntelRoutes(mux, "127.0.0.1:39190")
			session := fakeAwaitingLogin(t, rt, task, "awaiting_login")
			path := "/api/tasks/" + task.ID + "/login/confirm"
			body := "{}"
			if mode == "skip" {
				path = "/api/tasks/" + task.ID + "/login"
				body = `{"mode":"skip"}`
			}
			w := call(mux, "POST", path, body)
			if w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			select {
			case <-session.done:
			default:
				t.Fatal("login session leaked")
			}
			after, _ := s.Task(task.ID)
			if mode == "confirm" && (after.Login.Status != "ready" || after.Login.SessionState != "user_confirmed") {
				t.Fatal(after.Login)
			}
			if mode == "skip" && (after.Login.Mode != "skip" || after.Login.SessionState != "not_provided") {
				t.Fatal(after.Login)
			}
			if _, err := s.Action(task.ID, "start"); err != nil {
				t.Fatal("ready/explicitly skipped task cannot start", err)
			}
		})
	}
}

func TestLoginModeInstallDoesNotBlockStaticStart(t *testing.T) {
	s := testStore(t)
	task := runtimeTask(t, s, testProject(t, s))
	mutateTask(t, s, task.ID, func(t *Task) {
		t.Login = &TaskLoginPreparation{Mode: "install", Status: "not_requested", SessionState: "not_provided", CredentialIDs: []string{}}
	})
	if _, err := s.Action(task.ID, "start"); err != nil {
		t.Fatal("static start must not wait for login preparation", err)
	}
}

func TestLoginConfirmAutomaticallyResumesWaitingValidation(t *testing.T) {
	s := testStore(t)
	sample := managedSample(t, s)
	task := runtimeTask(t, s, testProject(t, s))
	rt := NewRuntimeIntegration(s, "fake")
	defer rt.Close()
	mux := http.NewServeMux()
	rt.RegisterIntelRoutes(mux, "127.0.0.1:39190")
	mutateTask(t, s, task.ID, func(t *Task) {
		t.Module = "both"
		t.Entry = "https://api.hydrare.test/orders"
		t.ClientEntry = "sample:" + sample.ID
		t.Status = "waiting_user"
		t.Validation = &ValidationStage{
			Status: "waiting_user", AgentReady: true,
			Candidates: []ValidationCandidate{{FindingID: "candidate-one", Title: "login candidate", Status: "pending"}},
			LoginGate:  &ValidationLoginGate{State: "waiting_user", Reason: "等待人工登录"},
		}
	})
	if err := s.transaction(func(tx *sql.Tx) error {
		q := QueueEntry{ID: task.ID + "_" + validationModule, ProjectID: task.ProjectID, TaskID: task.ID, Module: validationModule, Status: "waiting_user", CreatedAt: now(), UpdatedAt: now()}
		return save(tx, moduleQueueKind, q.ID, q)
	}); err != nil {
		t.Fatal(err)
	}
	session := fakeAwaitingLogin(t, rt, task, "awaiting_login")
	if w := call(mux, "POST", "/api/tasks/"+task.ID+"/login/confirm", "{}"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	select {
	case <-session.done:
	default:
		t.Fatal("login session leaked")
	}
	after, _ := s.Task(task.ID)
	if after.Login == nil || after.Login.Status != "ready" || after.Login.SessionState != "user_confirmed" {
		t.Fatal("login not ready", after.Login)
	}
	if after.Validation == nil || after.Validation.LoginGate == nil || after.Validation.LoginGate.State != "ready" || after.Validation.LoginGate.Decision != "confirmed" {
		t.Fatalf("login gate not resumed: validation=%+v gate=%+v", after.Validation, after.Validation.LoginGate)
	}
	var q QueueEntry
	if err := s.transaction(func(tx *sql.Tx) error {
		var e error
		q, e = get[QueueEntry](tx, moduleQueueKind, task.ID+"_"+validationModule)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	if q.Status != "queued" && q.Status != "running" {
		t.Fatal("validation queue not resumed", q.Status)
	}
	if after.Status != "queued" && after.Status != "running" {
		t.Fatal("task not resumed", after.Status)
	}
}

func TestPrepareValidationLoginStartsLoginSessionAfterStaticStage(t *testing.T) {
	s := testStore(t)
	sample := managedSample(t, s)
	task := runtimeTask(t, s, testProject(t, s))
	rt := NewRuntimeIntegration(s, "fake")
	defer rt.Close()
	mux := http.NewServeMux()
	rt.RegisterIntelRoutes(mux, "127.0.0.1:39190")
	mutateTask(t, s, task.ID, func(t *Task) {
		t.Module = "both"
		t.Entry = "https://api.hydrare.test/orders"
		t.ClientEntry = "sample:" + sample.ID
		if t.Runtime != nil {
			t.Runtime.Selection.Network = false
		}
		t.Status = "waiting_user"
		t.Login = &TaskLoginPreparation{Mode: "skip", Status: "not_requested", SessionState: "not_provided", CredentialIDs: []string{}}
		t.Validation = &ValidationStage{
			Status: "waiting_user", AgentReady: true,
			Candidates: []ValidationCandidate{{FindingID: "candidate-one", Title: "login candidate", Status: "pending"}},
			LoginGate:  &ValidationLoginGate{State: "waiting_user", Reason: "等待人工登录"},
		}
	})
	if err := s.transaction(func(tx *sql.Tx) error {
		q := QueueEntry{ID: task.ID + "_" + validationModule, ProjectID: task.ProjectID, TaskID: task.ID, Module: validationModule, Status: "waiting_user", CreatedAt: now(), UpdatedAt: now()}
		return save(tx, moduleQueueKind, q.ID, q)
	}); err != nil {
		t.Fatal(err)
	}
	w := call(mux, "POST", "/api/tasks/"+task.ID+"/validation/login", `{"decision":"prepare_login"}`)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var got Task
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Login == nil || got.Login.Mode != "install" || got.Login.Status != "preparing" || got.Login.RunID == "" {
		t.Fatalf("validation login preparation did not start: %+v", got.Login)
	}
	if got.Runtime == nil || !got.Runtime.Selection.Network {
		t.Fatalf("validation login preparation did not enable task network: %+v", got.Runtime)
	}
	rt.stopDeviceSession(task.ID)
}

func TestCannotConfirmBeforeAppPreparedAndRestartDoesNotAssumeLogin(t *testing.T) {
	s := testStore(t)
	task := runtimeTask(t, s, testProject(t, s))
	rt := NewRuntimeIntegration(s, "fake")
	defer rt.Close()
	mux := http.NewServeMux()
	rt.RegisterIntelRoutes(mux, "127.0.0.1:39190")
	session := fakeAwaitingLogin(t, rt, task, "preparing")
	if w := call(mux, "POST", "/api/tasks/"+task.ID+"/login/confirm", "{}"); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	select {
	case <-session.done:
		t.Fatal("invalid confirm canceled preparation")
	default:
	}
	rt.stopDeviceSession(task.ID)
	rt.recoverLoginPreparations()
	after, _ := s.Task(task.ID)
	if after.Login.Status != "interrupted" || after.Login.SessionState != "not_provided" {
		t.Fatal("restart fabricated a login", after.Login)
	}
}
