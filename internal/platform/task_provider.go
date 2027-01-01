package platform

import (
	"database/sql"
	"net/http"
	"strings"
)

func sameProviderHeaders(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

// switchTaskProvider updates every frozen runtime bundle of a task with the
// current provider configuration. Running workers keep their in-memory
// snapshot until they are canceled by the runtime integration, which lets the
// queued retry pick up the new provider from the persisted task.
func (s *Store) switchTaskProvider(taskID, providerID string) (Task, bool, error) {
	providerID = strings.TrimSpace(providerID)
	if providerID == "" {
		return Task{}, false, bad("provider_id 不能为空")
	}
	var out Task
	changed := false
	err := s.transaction(func(tx *sql.Tx) error {
		task, e := get[Task](tx, "task", taskID)
		if e != nil {
			return e
		}
		if _, _, e = contextInTx(tx, task.ProjectID, task.ID, true); e != nil {
			return e
		}
		if task.Mode != "native" || task.Runtime == nil {
			return bad("当前任务没有可调整的模型 Provider")
		}
		if task.Status == "deleting" {
			return &Error{409, "任务正在删除，不能调整模型 Provider"}
		}
		provider, e := get[RuntimeItem](tx, "runtime_providers", "runtime_providers:"+providerID)
		if e == errNotFound {
			return bad("Provider 不存在")
		}
		if e != nil {
			return e
		}
		if !provider.Enabled || !provider.CredentialConfigured {
			return bad("请选择已启用且已配置凭证的 Provider")
		}
		bundles := []*RuntimeBundle{task.Runtime, task.ClientRuntime, task.ValidationRuntime}
		hasBundle := false
		changes := []string{}
		for _, b := range bundles {
			if b == nil {
				continue
			}
			hasBundle = true
			old := b.Provider
			if old.ID != provider.ID || old.Name != provider.Name || old.Model != provider.Model || old.BaseURL != provider.BaseURL || old.APIFormat != provider.APIFormat || old.AuthMode != provider.AuthMode || old.ContextWindow != provider.ContextWindow || old.MaxOutputTokens != provider.MaxOutputTokens || !sameProviderHeaders(old.Headers, provider.Headers) {
				oldLabel := strings.TrimSpace(old.Name + " / " + old.Model)
				if old.Name == "" && old.Model == "" {
					oldLabel = old.ID
				}
				if oldLabel == "" {
					oldLabel = b.Selection.ProviderID
				}
				changes = append(changes, truncateText(oldLabel, 120)+" → "+truncateText(provider.Name+" / "+provider.Model, 120))
			}
			b.Selection.ProviderID = provider.ID
			b.Provider = provider
		}
		if !hasBundle {
			return bad("当前任务没有运行时 Provider 配置")
		}
		if len(changes) == 0 {
			out = task
			return nil
		}
		changed = true
		rows, e := queueRows(tx)
		if e != nil {
			return e
		}
		immediate := false
		for i := range rows {
			row := rows[i]
			if row.TaskID != task.ID {
				continue
			}
			switch row.Status {
			case "queued":
				row.RetryCount = 0
				row.RetryAt = ""
				row.DispatchReason = "模型供应商已切换，立即继续"
				row.UpdatedAt = now()
				if row.ID != "" {
					if e = save(tx, moduleQueueKind, row.ID, row); e != nil {
						return e
					}
				}
				immediate = true
			case "waiting_device", "waiting_user":
				row.DispatchReason = "模型供应商已切换"
				if row.ID != "" {
					if e = save(tx, moduleQueueKind, row.ID, row); e != nil {
						return e
					}
				}
			case "running":
				if row.RetryCount != -1 {
					row.RetryCount = -1
					if row.ID != "" {
						if e = save(tx, moduleQueueKind, row.ID, row); e != nil {
							return e
						}
					}
				}
			}
		}
		unique := make([]string, 0, len(changes))
		seen := map[string]bool{}
		for _, change := range changes {
			if !seen[change] {
				seen[change] = true
				unique = append(unique, change)
			}
		}
		message := "任务模型 Provider 已切换：" + strings.Join(unique, "；")
		if task.Status == "running" {
			message += "。当前执行回合将自动重启并使用新供应商"
		}
		event(&task, "runtime_config", message)
		task.UpdatedAt = now()
		out = task
		if e = save(tx, "task", task.ID, task); e != nil {
			return e
		}
		if immediate && task.Status == "queued" {
			if e = bumpQueue(tx); e != nil {
				return e
			}
			return s.dispatchModuleQueue(tx)
		}
		return nil
	})
	return out, changed, err
}

func (rt *RuntimeIntegration) cancelActiveTaskWorkers(taskID string) {
	generations := []string{}
	_ = rt.store.transaction(func(tx *sql.Tx) error {
		for generation, reservation := range rt.store.runtimeActive {
			if reservation.TaskID == taskID {
				generations = append(generations, generation)
			}
		}
		return nil
	})
	if len(generations) == 0 {
		return
	}
	rt.mu.Lock()
	for _, generation := range generations {
		if worker, ok := rt.workers[generation]; ok {
			worker.cancel()
		}
	}
	rt.mu.Unlock()
}

func (rt *RuntimeIntegration) registerTaskProviderRoute(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/tasks/{id}/provider", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ProviderID string `json:"provider_id"`
		}
		if !jsonBody(w, r, &in) {
			return
		}
		taskID := r.PathValue("id")
		before, e := rt.store.Task(taskID)
		if e != nil {
			respond(w, 200, nil, e)
			return
		}
		task, changed, e := rt.store.switchTaskProvider(taskID, in.ProviderID)
		if e == nil && changed && before.Status == "running" {
			rt.cancelActiveTaskWorkers(taskID)
		}
		respond(w, 200, task, e)
	})
}
