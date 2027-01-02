package platform

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"hydrare/internal/agent"
)

func (rt *RuntimeIntegration) recordNativeOperation(task Task, run RuntimeRun, op agent.OperationObservation, secrets *secretSet) error {
	// A legacy item without an ID cannot be safely paired across notifications.
	if op.ID == "" {
		return nil
	}
	key := auditStableID("native", task.ID, run.ID, op.ThreadID, op.ID)
	if op.Type == "commandExecution" {
		key = auditStableID("command", task.ID, run.ID, op.ThreadID, op.ID)
	}
	return rt.store.transaction(func(tx *sql.Tx) error {
		entry := OperationAudit{ID: key, Time: now(), Actor: "ai", Source: "native", Action: op.Type, Summary: map[string]string{"commandExecution": "执行命令", "mcpToolCall": "调用 MCP 工具", "dynamicToolCall": "调用动态工具", "fileChange": "修改工作区文件", "webSearch": "检索网页"}[op.Type], Status: "running", ProjectID: task.ProjectID, TaskID: task.ID, TaskName: task.Name, RunID: run.ID, QueueID: run.QueueID, Module: run.Module, Details: map[string]any{"item_id": op.ID, "thread_id": op.ThreadID, "command": op.Command, "cwd": op.CWD, "server": op.Server, "tool": op.Tool}}
		var old OperationAudit
		var raw []byte
		if err := tx.QueryRow("SELECT body FROM operation_audit WHERE id=?", key).Scan(&raw); err == nil {
			if err = json.Unmarshal(raw, &old); err != nil {
				return err
			}
			if old.Status != "running" {
				return nil
			}
			entry.Time = old.Time
			for key, value := range old.Details {
				if current, ok := entry.Details[key]; !ok || current == "" {
					entry.Details[key] = value
				}
			}
		} else if err != sql.ErrNoRows {
			return err
		}
		if len(op.Arguments) > 0 {
			var args any
			if json.Unmarshal(op.Arguments, &args) == nil {
				if strings.HasSuffix(op.Tool, "device_ui_action") {
					if fields, ok := args.(map[string]any); ok {
						describeUIInput(fields)
					}
				}
				entry.Details["arguments"] = args
			}
		}
		if len(op.Changes) > 0 {
			var changes []struct {
				Path string          `json:"path"`
				Kind json.RawMessage `json:"kind"`
			}
			if json.Unmarshal(op.Changes, &changes) == nil {
				files := []any{}
				for _, change := range changes {
					if len(files) >= 100 {
						break
					}
					var kind any
					_ = json.Unmarshal(change.Kind, &kind)
					files = append(files, map[string]any{"path": change.Path, "kind": kind})
				}
				entry.Details["files"] = files
			}
		}
		if len(op.Error) > 0 && string(op.Error) != "null" {
			var problem any
			if json.Unmarshal(op.Error, &problem) == nil {
				entry.Details["error"] = problem
			}
		}
		if op.Phase == "completed" {
			entry.Details["start_time_unknown"] = old.ID == ""
			entry.Status = "success"
			if op.Status == "failed" || op.Status == "cancelled" {
				entry.Status = "failure"
			}
			entry.FinishedAt = now()
			start, _ := time.Parse(time.RFC3339Nano, entry.Time)
			end, _ := time.Parse(time.RFC3339Nano, entry.FinishedAt)
			entry.DurationMS = max(0, end.Sub(start).Milliseconds())
		}
		if op.Tool == "skill_read" && op.Phase == "completed" && op.Status == "completed" {
			var args struct{ ID string }
			if json.Unmarshal(op.Arguments, &args) == nil {
				current, err := get[Task](tx, "task", task.ID)
				if err != nil {
					return err
				}
				if bundle := runtimeForModule(current, run.Module); bundle != nil {
					for _, skill := range bundle.Skills {
						if skill.ID == args.ID {
							use := CapabilityUse{ID: key, Kind: "skill", CapabilityID: skill.ID, Name: skill.Name, Module: run.Module, RunID: run.ID, ThreadID: op.ThreadID, Status: "loaded", Source: "native_skill_read"}
							putCapabilityUse(&current, use)
							if err = recordSkillUseTx(tx, current, run.Module, run.ID, use); err != nil {
								return err
							}
							if err = save(tx, "task", current.ID, current); err != nil {
								return err
							}
							break
						}
					}
				}
			}
		}
		if op.Tool == "read" && op.Type == "dynamicToolCall" && op.Phase == "completed" && op.Status == "completed" {
			if skillID := skillIDFromArguments(entry.Details["arguments"]); skillID != "" && skillID != runtimeEnvironmentSkillID {
				current, err := get[Task](tx, "task", task.ID)
				if err != nil {
					return err
				}
				if bundle := runtimeForModule(current, run.Module); bundle != nil {
					for _, skill := range bundle.Skills {
						if skill.ID == skillID {
							use := CapabilityUse{ID: key, Kind: "skill", CapabilityID: skill.ID, Name: skill.Name, Module: run.Module, RunID: run.ID, ThreadID: op.ThreadID, Status: "loaded", Source: "native_file_read"}
							putCapabilityUse(&current, use)
							if err = recordSkillUseTx(tx, current, run.Module, run.ID, use); err != nil {
								return err
							}
							if err = save(tx, "task", current.ID, current); err != nil {
								return err
							}
							break
						}
					}
				}
			}
		}
		if (op.Tool == "shell" || op.Tool == "bash" || op.Type == "commandExecution") && op.Phase == "completed" && op.Status == "completed" {
			command := op.Command
			if args, ok := entry.Details["arguments"].(map[string]any); ok {
				if value, ok := args["command"].(string); ok && value != "" {
					command = value
				}
			}
			if ids := skillIDsFromCommand(command); len(ids) > 0 {
				current, err := get[Task](tx, "task", task.ID)
				if err != nil {
					return err
				}
				if bundle := runtimeForModule(current, run.Module); bundle != nil {
					matched := false
					for _, skill := range bundle.Skills {
						for _, id := range ids {
							if skill.ID != id {
								continue
							}
							use := CapabilityUse{ID: key + "_skill_" + skill.ID, Kind: "skill", CapabilityID: skill.ID, Name: skill.Name, Module: run.Module, RunID: run.ID, ThreadID: op.ThreadID, Status: "loaded", Source: "command_skill_read"}
							putCapabilityUse(&current, use)
							if err = recordSkillUseTx(tx, current, run.Module, run.ID, use); err != nil {
								return err
							}
							matched = true
						}
					}
					if matched {
						if err = save(tx, "task", current.ID, current); err != nil {
							return err
						}
					}
				}
			}
		}
		if op.Type == "mcpToolCall" && op.Server != "" && op.Server != reservedIntelMCPID && op.Tool != "" {
			toolName := strings.TrimPrefix(op.Tool, op.Server+"__")
			if toolName == "" {
				toolName = op.Tool
			}
			status, detail := "running", ""
			if op.Phase == "completed" {
				status = "success"
				if op.Status == "failed" || op.Status == "cancelled" {
					status = "failure"
				}
				if len(op.Error) > 0 && string(op.Error) != "null" {
					detail = truncateText(string(op.Error), 500)
				}
			}
			if err := upsertToolUseTx(tx, toolUseRow{
				ID: "tooluse_" + key, OccurredNS: stampToNS(entry.Time), Kind: "mcp",
				TargetID: toolName, TargetName: toolName, Server: op.Server, Tool: toolName,
				TaskID: task.ID, ProjectID: task.ProjectID, TaskName: task.Name,
				Module: run.Module, RunID: run.ID, Status: status, Source: "native_mcp", Detail: detail,
			}); err != nil {
				return err
			}
		}
		return writeOperationAuditTx(tx, entry)
	})
}

func skillIDFromArguments(raw any) string {
	args, _ := raw.(map[string]any)
	for _, key := range []string{"path", "file_path", "filePath"} {
		if value, ok := args[key].(string); ok {
			if id := skillIDFromPath(value); id != "" {
				return id
			}
		}
	}
	return ""
}

func describeUIInput(fields map[string]any) {
	if value, ok := fields["text"].(string); ok {
		fields["input_chars"] = len([]rune(value))
	}
}
