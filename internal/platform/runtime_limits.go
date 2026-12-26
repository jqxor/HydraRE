package platform

import (
	"database/sql"
	"net/http"
)

type RuntimeLimits struct {
	AgentConcurrency       int   `json:"agent_concurrency"`
	SubagentConcurrency    int   `json:"subagent_concurrency"`
	ToolConcurrency        int   `json:"tool_concurrency"`
	LightToolConcurrency   int   `json:"light_tool_concurrency"`
	ShellConcurrency       int   `json:"shell_concurrency"`
	DelegationDepth        int   `json:"delegation_depth"`
	DelegationGraceSeconds int   `json:"delegation_grace_seconds"`
	TaskTokenBudget        int64 `json:"task_token_budget"`
	ToolMemoryMiB          int   `json:"tool_memory_mib"`
}

func defaultRuntimeLimits() RuntimeLimits {
	return RuntimeLimits{
		AgentConcurrency: 6, SubagentConcurrency: 6, ToolConcurrency: 2, LightToolConcurrency: 4, ShellConcurrency: 4,
		DelegationDepth: 4, DelegationGraceSeconds: 600, ToolMemoryMiB: 6144,
	}
}

func normalizedRuntimeLimits(v RuntimeLimits) RuntimeLimits {
	defaults := defaultRuntimeLimits()
	if v.LightToolConcurrency == 0 {
		v.LightToolConcurrency = defaults.LightToolConcurrency
	}
	if v.ShellConcurrency == 0 {
		v.ShellConcurrency = defaults.ShellConcurrency
	}
	if v.SubagentConcurrency == 0 {
		v.SubagentConcurrency = defaults.SubagentConcurrency
	}
	if v.DelegationDepth == 0 {
		v.DelegationDepth = defaults.DelegationDepth
	}
	if v.DelegationGraceSeconds == 0 {
		v.DelegationGraceSeconds = defaults.DelegationGraceSeconds
	}
	if v.ToolMemoryMiB == 0 {
		v.ToolMemoryMiB = 6144
	}
	return v
}

func (s *Store) RuntimeLimits() (RuntimeLimits, error) {
	if cached := s.runtimeLimits.Load(); cached != nil {
		return *cached, nil
	}
	value := defaultRuntimeLimits()
	err := s.transaction(func(tx *sql.Tx) error {
		saved, err := get[RuntimeLimits](tx, "runtime_meta", "runtime_meta:limits")
		if err == errNotFound {
			return nil
		}
		if err != nil {
			return err
		}
		value = normalizedRuntimeLimits(saved)
		return nil
	})
	if err == nil {
		s.runtimeLimits.CompareAndSwap(nil, &value)
	}
	if current := s.runtimeLimits.Load(); current != nil {
		return *current, err
	}
	return value, err
}

func (s *Store) SaveRuntimeLimits(value RuntimeLimits) (RuntimeLimits, error) {
	s.runtimeLimitsMu.Lock()
	defer s.runtimeLimitsMu.Unlock()
	value = normalizedRuntimeLimits(value)
	if value.AgentConcurrency < 1 || value.AgentConcurrency > 16 || value.ToolConcurrency < 1 || value.ToolConcurrency > 8 {
		return RuntimeLimits{}, bad("Agent 并发须为1–16，工具并发须为1–8的整数")
	}
	if value.SubagentConcurrency < 1 || value.SubagentConcurrency > 16 || value.ShellConcurrency < 1 || value.ShellConcurrency > 16 || value.DelegationDepth < 1 || value.DelegationDepth > 8 {
		return RuntimeLimits{}, bad("子 Agent 并发须为1–16，Shell/外部工具并发须为1–16，委派深度须为1–8的整数")
	}
	if value.DelegationGraceSeconds < 30 || value.DelegationGraceSeconds > 3600 {
		return RuntimeLimits{}, bad("委派等待上限须为30–3600秒")
	}
	if value.TaskTokenBudget < 0 || value.TaskTokenBudget > 100_000_000 {
		return RuntimeLimits{}, bad("任务 token 预算须为0–100000000（0 表示不限制）")
	}
	if value.LightToolConcurrency < 1 || value.LightToolConcurrency > 4 || value.ToolMemoryMiB < 4096 || value.ToolMemoryMiB > 65536 {
		return RuntimeLimits{}, bad("轻量工具并发须为1–4，工具内存预算须为4096–65536 MiB")
	}
	err := s.transaction(func(tx *sql.Tx) error { return save(tx, "runtime_meta", "runtime_meta:limits", value) })
	if err == nil {
		s.runtimeLimits.Store(&value)
	}
	return value, err
}

func (s *Store) registerRuntimeLimits(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/runtime/limits", func(w http.ResponseWriter, r *http.Request) {
		value, err := s.RuntimeLimits()
		respond(w, 200, value, err)
	})
	mux.HandleFunc("PUT /api/runtime/limits", func(w http.ResponseWriter, r *http.Request) {
		var value RuntimeLimits
		if !jsonBody(w, r, &value) {
			return
		}
		saved, err := s.SaveRuntimeLimits(value)
		respond(w, 200, saved, err)
	})
}
