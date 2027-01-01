package platform

import (
	"database/sql"
	"encoding/json"
	"hydrare/internal/localtime"
	"hydrare/internal/traffic"
	"net/http"
	"strings"
)

type LoginObservation struct {
	State  string `json:"state"`
	FlowID string `json:"flow_id"`
	RunID  string `json:"run_id"`
	At     string `json:"at"`
	Signal string `json:"signal"`
}
type ValidationLoginGate struct {
	State      string `json:"state"`
	Reason     string `json:"reason"`
	Decision   string `json:"decision,omitempty"`
	DecisionAt string `json:"decision_at,omitempty"`
	FlowID     string `json:"flow_id,omitempty"`
}

func observeLoginState(x traffic.Exchange) *LoginObservation {
	if x.Source != "device" || x.State != "completed" || trafficPayloadKind(x) != "http_plaintext" || len(x.Response.Body) > 2<<20 {
		return nil
	}
	var data any
	if json.Unmarshal(x.Response.Body, &data) != nil {
		return nil
	}
	var found *LoginObservation
	var walk func(any, int, string)
	walk = func(value any, depth int, path string) {
		if depth > 4 || found != nil {
			return
		}
		if v, ok := value.(map[string]any); ok {
			for k, item := range v {
				key := strings.ToLower(k)
				if key == "islogin" || key == "is_login" || key == "authenticated" {
					if flag, ok := item.(bool); ok {
						state := "logged_out"
						if flag {
							state = "authenticated"
						}
						found = &LoginObservation{State: state, FlowID: x.ID, At: x.StartedAt, Signal: path + "/" + k}
						return
					}
				}
			}
			for k, item := range v {
				if len(k) < 80 {
					walk(item, depth+1, path+"/"+k)
				}
			}
		}
	}
	walk(data, 0, "")
	return found
}
func (s *Store) recordLoginObservation(taskID, runID string, x traffic.Exchange) error {
	observation := observeLoginState(x)
	if observation == nil {
		return nil
	}
	observation.RunID = runID
	return s.transaction(func(tx *sql.Tx) error {
		t, err := get[Task](tx, "task", taskID)
		if err != nil {
			return err
		}
		if old := t.LoginObservation; old != nil && !localtime.After(observation.At, old.At) {
			return nil
		}
		if old := t.LoginObservation; old != nil && old.RunID == runID && old.State == observation.State && old.Signal == observation.Signal {
			return nil
		}
		t.LoginObservation = observation
		return save(tx, "task", t.ID, t)
	})
}
func evaluateLoginGate(t Task) ValidationLoginGate {
	gate := ValidationLoginGate{State: "ready", Reason: "当前候选不需要移动端登录门"}
	if !mobileValidation(t) || t.Validation == nil || len(t.Validation.Candidates) == 0 {
		return gate
	}
	if old := t.Validation.LoginGate; old != nil && old.Decision != "" {
		gate = *old
		if t.LoginObservation == nil || !localtime.After(t.LoginObservation.At, gate.DecisionAt) {
			return gate
		}
	}
	if observed := t.LoginObservation; observed != nil {
		if observed.State == "authenticated" && t.Login != nil && observed.RunID == t.Login.RunID && t.Login.Mode == "install" {
			return ValidationLoginGate{State: "ready", Reason: "本任务设备明文响应明确报告登录；仅为该时点观察", FlowID: observed.FlowID}
		}
		if observed.State == "logged_out" && (t.Login == nil || !localtime.After(t.Login.ConfirmedAt, observed.At)) {
			return ValidationLoginGate{State: "waiting_user", Reason: "本任务启动流量明确报告未登录", FlowID: observed.FlowID}
		}
	}
	if t.Login != nil && t.Login.Status == "ready" && t.Login.SessionState == "user_confirmed" {
		return ValidationLoginGate{State: "ready", Reason: "用户已确认人工登录；账号有效性仍需只读核实"}
	}
	return ValidationLoginGate{State: "waiting_user", Reason: "未提供登录准备或明确登录观察；等待用户登录确认，可选择只继续无需登录的验证"}
}
func applyLoginGateTx(tx *sql.Tx, t *Task, q *QueueEntry) (bool, error) {
	if q.Module != validationModule || t.Validation == nil {
		return false, nil
	}
	gate := evaluateLoginGate(*t)
	t.Validation.LoginGate = &gate
	if gate.State != "waiting_user" {
		return false, nil
	}
	q.Status, q.UpdatedAt = "waiting_user", now()
	t.Validation.Status = "waiting_user"
	setTaskStatus(t, "waiting_user")
	event(t, "waiting_user", gate.Reason)
	if err := save(tx, moduleQueueKind, q.ID, *q); err != nil {
		return true, err
	}
	if err := save(tx, "task", t.ID, *t); err != nil {
		return true, err
	}
	return true, bumpQueue(tx)
}
func (s *Store) resumeValidationWithLoginTx(tx *sql.Tx, task *Task, decision, reason string) error {
	if task == nil || task.Validation == nil {
		return bad("缺少动态验证阶段")
	}
	q, e := get[QueueEntry](tx, moduleQueueKind, task.ID+"_"+validationModule)
	if e != nil {
		return e
	}
	if q.Status != "waiting_user" {
		return &Error{409, "验证队列状态已改变"}
	}
	state := "ready"
	if decision == "continue_without_login" {
		state = "waived"
		for i, c := range task.Validation.Candidates {
			h := hypothesisForCandidateTx(tx, *task, c)
			if h == nil || h.RequiresLogin == nil || *h.RequiresLogin {
				task.Validation.Candidates[i].Status = "blocked"
				task.Validation.Candidates[i].Detail = "用户未提供登录态，登录依赖由宿主阻塞；不作为未复现或安全结论"
			}
		}
	} else if decision == "confirmed" && task.GoalReview != nil {
		for i := range task.Validation.Candidates {
			c := &task.Validation.Candidates[i]
			if c.Status == "blocked" || c.Status == "unverified" {
				c.Status = "pending"
				c.AttemptID = ""
			}
		}
	}
	task.Validation.LoginGate = &ValidationLoginGate{State: state, Decision: decision, DecisionAt: now(), Reason: reason}
	task.Validation.Status = "queued"
	q.Status, q.UpdatedAt = "queued", now()
	setTaskStatus(task, "queued")
	event(task, "login_gate", reason)
	if e = save(tx, moduleQueueKind, q.ID, q); e != nil {
		return e
	}
	if e = save(tx, "task", task.ID, *task); e != nil {
		return e
	}
	if e = bumpQueue(tx); e != nil {
		return e
	}
	return s.dispatchModuleQueue(tx)
}

// prepareValidationLogin defers installing and opening the App until after
// static analysis reached the appended validation stage. The login gate stays
// waiting_user while the device session runs; /login/confirm then resumes the
// validation queue automatically.
func (rt *RuntimeIntegration) prepareValidationLogin(taskID string) (Task, error) {
	var previous *TaskLoginPreparation
	err := rt.store.transaction(func(tx *sql.Tx) error {
		task, e := get[Task](tx, "task", taskID)
		if e != nil {
			return e
		}
		if task.Status != "waiting_user" || task.Validation == nil {
			return &Error{409, "任务当前没有等待人工登录的动态验证"}
		}
		if !mobileValidation(task) {
			return bad("当前任务不需要移动端登录准备")
		}
		q, e := get[QueueEntry](tx, moduleQueueKind, task.ID+"_"+validationModule)
		if e != nil {
			return e
		}
		if q.Status != "waiting_user" {
			return &Error{409, "验证队列状态已改变"}
		}
		if task.Login != nil && loginInProgress(task.Login) {
			return &Error{409, "登录准备正在进行中"}
		}
		if task.Login != nil && task.Login.Mode == "install" && task.Login.Status == "ready" && task.Login.SessionState == "user_confirmed" {
			return &Error{409, "登录态已确认，请直接继续验证"}
		}
		previous = task.Login
		task.Login = &TaskLoginPreparation{Mode: "install", Status: "not_requested", SessionState: "not_provided", CredentialIDs: []string{}}
		task.UpdatedAt = now()
		event(&task, "login", "已申请登录态：安装并打开所选 App，等待人工登录后继续动态验证")
		return save(tx, "task", task.ID, task)
	})
	if err != nil {
		return Task{}, err
	}
	started, err := rt.startTaskLogin(taskID)
	if err != nil {
		_ = rt.store.transaction(func(tx *sql.Tx) error {
			current, e := get[Task](tx, "task", taskID)
			if e != nil {
				return e
			}
			current.Login = previous
			return save(tx, "task", current.ID, current)
		})
		return Task{}, err
	}
	return started, nil
}

func (rt *RuntimeIntegration) registerValidationLogin(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/tasks/{id}/validation/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Decision string `json:"decision"`
		}
		if !jsonBody(w, r, &in) {
			return
		}
		if in.Decision == "prepare_login" {
			task, err := rt.prepareValidationLogin(r.PathValue("id"))
			respond(w, 200, task, err)
			return
		}
		if in.Decision != "confirmed" && in.Decision != "continue_without_login" {
			respond(w, 400, nil, bad("decision 必须为 confirmed、continue_without_login 或 prepare_login"))
			return
		}
		var task Task
		err := rt.store.transaction(func(tx *sql.Tx) error {
			var e error
			task, e = get[Task](tx, "task", r.PathValue("id"))
			if e != nil {
				return e
			}
			if task.Status != "waiting_user" || task.Validation == nil {
				return &Error{409, "任务当前没有等待登录"}
			}
			q, e := get[QueueEntry](tx, moduleQueueKind, task.ID+"_"+validationModule)
			if e != nil {
				return e
			}
			if q.Status != "waiting_user" {
				return &Error{409, "验证队列状态已改变"}
			}
			reason := "用户确认已在设备完成登录；仍须核实实际账号与会话"
			if in.Decision == "continue_without_login" {
				reason = "用户明确选择无登录验证；登录依赖候选由宿主阻塞"
			}
			return rt.store.resumeValidationWithLoginTx(tx, &task, in.Decision, reason)
		})
		respond(w, 200, task, err)
	})
}
