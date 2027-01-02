package platform

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"hydrare/internal/localtime"
)

// tool_usage is the durable local counter behind the "工具统计" catalog. Each
// row is one real invocation: a Skill load/read or an MCP tool call (host
// hydrare_intel MCP tools and external lazy MCP servers).
type toolUseRow struct {
	ID         string
	OccurredNS int64
	Kind       string
	TargetID   string
	TargetName string
	Server     string
	Tool       string
	TaskID     string
	ProjectID  string
	TaskName   string
	Module     string
	RunID      string
	Status     string
	Source     string
	Detail     string
}

const toolUsageSchema = `CREATE TABLE IF NOT EXISTS tool_usage (
 id TEXT PRIMARY KEY,
 occurred_ns INTEGER NOT NULL,
 kind TEXT NOT NULL,
 target_id TEXT NOT NULL DEFAULT '',
 target_name TEXT NOT NULL DEFAULT '',
 server TEXT NOT NULL DEFAULT '',
 tool TEXT NOT NULL DEFAULT '',
 task_id TEXT NOT NULL DEFAULT '',
 project_id TEXT NOT NULL DEFAULT '',
 task_name TEXT NOT NULL DEFAULT '',
 module TEXT NOT NULL DEFAULT '',
 run_id TEXT NOT NULL DEFAULT '',
 status TEXT NOT NULL DEFAULT '',
 source TEXT NOT NULL DEFAULT '',
 detail TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS tool_usage_time ON tool_usage(occurred_ns DESC);
CREATE INDEX IF NOT EXISTS tool_usage_kind ON tool_usage(kind,server,tool,target_id);
CREATE TABLE IF NOT EXISTS tool_usage_migrations (id TEXT PRIMARY KEY);`

type toolStatSkill struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Uses       int64  `json:"uses"`
	Success    int64  `json:"success"`
	Tasks      int64  `json:"tasks"`
	LastUsedAt string `json:"last_used_at,omitempty"`
	Configured bool   `json:"configured"`
	Enabled    bool   `json:"enabled"`
}

type toolStatMCPTool struct {
	Tool       string `json:"tool"`
	Name       string `json:"name"`
	Uses       int64  `json:"uses"`
	Success    int64  `json:"success"`
	Tasks      int64  `json:"tasks"`
	LastUsedAt string `json:"last_used_at,omitempty"`
}

type toolStatMCPServer struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Host       bool              `json:"host,omitempty"`
	Configured bool              `json:"configured"`
	Enabled    bool              `json:"enabled"`
	Uses       int64             `json:"uses"`
	Success    int64             `json:"success"`
	Tasks      int64             `json:"tasks"`
	LastUsedAt string            `json:"last_used_at,omitempty"`
	Tools      []toolStatMCPTool `json:"tools"`
}

type toolStatRecent struct {
	ID         string `json:"id"`
	Time       string `json:"time"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Server     string `json:"server,omitempty"`
	Tool       string `json:"tool,omitempty"`
	TaskID     string `json:"task_id,omitempty"`
	TaskName   string `json:"task_name,omitempty"`
	Module     string `json:"module,omitempty"`
	Status     string `json:"status"`
	Source     string `json:"source,omitempty"`
	OccurredNS int64  `json:"-"`
}

type toolStatsResponse struct {
	GeneratedAt          string              `json:"generated_at"`
	SkillTotalUses       int64               `json:"skill_total_uses"`
	MCPTotalUses         int64               `json:"mcp_total_uses"`
	HostMCPTotalUses     int64               `json:"host_mcp_total_uses"`
	ExternalMCPTotalUses int64               `json:"external_mcp_total_uses"`
	SkillUsed            int                 `json:"skill_used"`
	SkillConfigured      int                 `json:"skill_configured"`
	MCPUsed              int                 `json:"mcp_used"`
	MCPConfigured        int                 `json:"mcp_configured"`
	Skills               []toolStatSkill     `json:"skills"`
	MCPServers           []toolStatMCPServer `json:"mcp_servers"`
	Recent               []toolStatRecent    `json:"recent"`
}

type toolCatalogItem struct {
	ID      string
	Name    string
	Enabled bool
}

func (s *Store) initToolUsage() error {
	if _, err := s.db.Exec(toolUsageSchema); err != nil {
		return err
	}
	return s.transaction(func(tx *sql.Tx) error {
		var marker string
		err := tx.QueryRow("SELECT id FROM tool_usage_migrations WHERE id='backfill-v2'").Scan(&marker)
		if err == nil {
			return nil
		}
		if err != sql.ErrNoRows {
			return err
		}
		if err = backfillToolUsageTx(tx); err != nil {
			return err
		}
		_, err = tx.Exec("INSERT OR IGNORE INTO tool_usage_migrations(id) VALUES('backfill-v2')")
		return err
	})
}

// Backfill derives historical usage from records that predate the dedicated
// counter: Skill traces stored on tasks and audited internal MCP calls.
func backfillToolUsageTx(tx *sql.Tx) error {
	skillNames := map[string]string{}
	rows, err := tx.Query("SELECT id,coalesce(json_extract(body,'$.id'),''),coalesce(json_extract(body,'$.name'),'') FROM records WHERE kind='runtime_skills'")
	if err != nil {
		return err
	}
	for rows.Next() {
		var recordID, id, name string
		if err := rows.Scan(&recordID, &id, &name); err != nil {
			rows.Close()
			return err
		}
		if id == "" {
			id = strings.TrimPrefix(recordID, "runtime_skills:")
		}
		if id != "" {
			skillNames[id] = name
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	tasks, err := tx.Query(`SELECT coalesce(json_extract(body,'$.id'),''),coalesce(json_extract(body,'$.name'),''),coalesce(json_extract(body,'$.project_id'),''),coalesce(json_extract(body,'$.capability_uses'),'[]') FROM records WHERE kind='task'`)
	if err != nil {
		return err
	}
	for tasks.Next() {
		var taskID, taskName, projectID, rawUses string
		if err := tasks.Scan(&taskID, &taskName, &projectID, &rawUses); err != nil {
			tasks.Close()
			return err
		}
		if taskID == "" || rawUses == "" {
			continue
		}
		var uses []CapabilityUse
		if json.Unmarshal([]byte(rawUses), &uses) != nil {
			continue
		}
		for _, use := range uses {
			if use.Kind != "skill" || use.CapabilityID == "" {
				continue
			}
			row := skillUseRow(taskID, projectID, taskName, use.Module, use.RunID, use)
			if err := insertToolUseTx(tx, row); err != nil {
				tasks.Close()
				return err
			}
		}
	}
	if err = tasks.Err(); err != nil {
		tasks.Close()
		return err
	}
	tasks.Close()

	audits, err := tx.Query("SELECT body FROM operation_audit")
	if err != nil {
		return err
	}
	for audits.Next() {
		var raw []byte
		if err := audits.Scan(&raw); err != nil {
			audits.Close()
			return err
		}
		if !bytes.Contains(raw, []byte("/api/internal/")) && !bytes.Contains(raw, []byte(`"action":"mcpToolCall"`)) && !bytes.Contains(raw, []byte(`"action":"dynamicToolCall"`)) && !bytes.Contains(raw, []byte(`"action":"command"`)) {
			continue
		}
		var entry OperationAudit
		if json.Unmarshal(raw, &entry) != nil {
			continue
		}
		for _, row := range toolUsageFromAudit(entry, skillNames) {
			if err := insertToolUseTx(tx, row); err != nil {
				audits.Close()
				return err
			}
		}
	}
	err = audits.Err()
	audits.Close()
	return err
}

func toolUsageFromAudit(entry OperationAudit, skillNames map[string]string) []toolUseRow {
	if entry.ID == "" || entry.TaskID == "" || entry.Actor != "ai" {
		return nil
	}
	occurred := stampToNS(entry.Time)
	status := normalizeToolStatus(entry.Status)
	if strings.HasPrefix(entry.Path, "/api/internal/") {
		if entry.Path == "/api/internal/mcp/call" {
			request, _ := entry.Details["request"].(map[string]any)
			server := strings.TrimSpace(stringValue(request["server"]))
			tool := strings.TrimSpace(stringValue(request["tool"]))
			if server == "" || tool == "" {
				return nil
			}
			return []toolUseRow{{
				ID: "tooluse_" + entry.ID, OccurredNS: occurred, Kind: "mcp",
				TargetID: tool, TargetName: tool, Server: server, Tool: tool,
				TaskID: entry.TaskID, ProjectID: entry.ProjectID, TaskName: entry.TaskName,
				Module: entry.Module, RunID: entry.RunID, Status: status, Source: "mcp_call",
			}}
		}
		tool := mcpToolNameForPath(entry.Path)
		if header, _ := entry.Details["mcp_tool"].(string); strings.TrimSpace(header) != "" {
			tool = strings.TrimSpace(header)
		}
		if tool == "" {
			return nil
		}
		return []toolUseRow{{
			ID: "tooluse_" + entry.ID, OccurredNS: occurred, Kind: "mcp",
			TargetID: tool, TargetName: tool, Server: reservedIntelMCPID, Tool: tool,
			TaskID: entry.TaskID, ProjectID: entry.ProjectID, TaskName: entry.TaskName,
			Module: entry.Module, RunID: entry.RunID, Status: status, Source: "host_mcp",
		}}
	}
	switch entry.Action {
	case "mcpToolCall":
		server := strings.TrimSpace(stringValue(entry.Details["server"]))
		tool := strings.TrimSpace(stringValue(entry.Details["tool"]))
		if server == "" || server == reservedIntelMCPID {
			return nil
		}
		if tool = strings.TrimPrefix(tool, server+"__"); tool == "" {
			return nil
		}
		return []toolUseRow{{
			ID: "tooluse_" + entry.ID, OccurredNS: occurred, Kind: "mcp",
			TargetID: tool, TargetName: tool, Server: server, Tool: tool,
			TaskID: entry.TaskID, ProjectID: entry.ProjectID, TaskName: entry.TaskName,
			Module: entry.Module, RunID: entry.RunID, Status: status, Source: "native_mcp",
		}}
	case "dynamicToolCall":
		if strings.TrimSpace(stringValue(entry.Details["tool"])) != "read" {
			return nil
		}
		arguments, _ := entry.Details["arguments"].(map[string]any)
		skillID := skillIDFromPath(stringValue(arguments["path"]))
		if skillID == "" || skillID == runtimeEnvironmentSkillID {
			return nil
		}
		name := skillNames[skillID]
		if name == "" {
			name = skillID
		}
		use := CapabilityUse{ID: entry.ID, Kind: "skill", CapabilityID: skillID, Name: name, Module: entry.Module, RunID: entry.RunID, Status: "loaded", Source: "native_file_read", CreatedAt: entry.Time, UpdatedAt: entry.Time}
		return []toolUseRow{skillUseRow(entry.TaskID, entry.ProjectID, entry.TaskName, entry.Module, entry.RunID, use)}
	case "command":
		command := stringValue(entry.Details["command"])
		if command == "" {
			return nil
		}
		rows := []toolUseRow{}
		for _, skillID := range skillIDsFromCommand(command) {
			name := skillNames[skillID]
			if name == "" {
				name = skillID
			}
			use := CapabilityUse{ID: entry.ID + "_skill_" + skillID, Kind: "skill", CapabilityID: skillID, Name: name, Module: entry.Module, RunID: entry.RunID, Status: "loaded", Source: "command_skill_read", CreatedAt: entry.Time, UpdatedAt: entry.Time}
			rows = append(rows, skillUseRow(entry.TaskID, entry.ProjectID, entry.TaskName, entry.Module, entry.RunID, use))
		}
		return rows
	}
	return nil
}

func skillUseRow(taskID, projectID, taskName, module, runID string, use CapabilityUse) toolUseRow {
	if use.Module != "" {
		module = use.Module
	}
	if use.RunID != "" {
		runID = use.RunID
	}
	name := strings.TrimSpace(use.Name)
	if name == "" {
		name = use.CapabilityID
	}
	when := use.UpdatedAt
	if when == "" {
		when = use.CreatedAt
	}
	id := "tooluse_skill_" + taskID + "_" + use.ID
	if use.ID == "" {
		id = auditStableID("tooluse", "skill", taskID, use.CapabilityID, when)
	}
	status := normalizeToolStatus(use.Status)
	if status == "unknown" || status == "" {
		status = "loaded"
	}
	return toolUseRow{
		ID: id, OccurredNS: stampToNS(when), Kind: "skill",
		TargetID: use.CapabilityID, TargetName: name,
		TaskID: taskID, ProjectID: projectID, TaskName: taskName, Module: module, RunID: runID,
		Status: status, Source: use.Source, Detail: truncateText(use.Detail, 500),
	}
}

func recordSkillUseTx(tx *sql.Tx, task Task, module, runID string, use CapabilityUse) error {
	if use.Kind != "skill" || use.CapabilityID == "" {
		return nil
	}
	return insertToolUseTx(tx, skillUseRow(task.ID, task.ProjectID, task.Name, module, runID, use))
}

func recordHostMCPUseTx(tx *sql.Tx, entry OperationAudit, session *intelSession, tool string, occurredNS int64) error {
	if session == nil || tool == "" || entry.Path == "/api/internal/mcp/call" || !strings.HasPrefix(entry.Path, "/api/internal/") {
		return nil
	}
	return insertToolUseTx(tx, toolUseRow{
		ID: "tooluse_" + entry.ID, OccurredNS: occurredNS, Kind: "mcp",
		TargetID: tool, TargetName: tool, Server: reservedIntelMCPID, Tool: tool,
		TaskID: session.taskID, ProjectID: session.projectID, TaskName: session.taskName, Module: session.module,
		RunID: session.runID, Status: normalizeToolStatus(entry.Status), Source: "host_mcp",
	})
}

func normalizeToolStatus(status string) string {
	switch status {
	case "success", "failure", "running", "loaded", "completed":
		return status
	case "failed", "cancelled", "interrupted":
		return "failure"
	default:
		return "unknown"
	}
}

func stampToNS(value string) int64 {
	if stamp, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return stamp.UnixNano()
	}
	return time.Now().UnixNano()
}

func nsToStamp(ns int64) string {
	if ns <= 0 {
		return ""
	}
	return localtime.StampAt(time.Unix(0, ns))
}

func insertToolUseTx(tx *sql.Tx, row toolUseRow) error {
	_, err := tx.Exec(`INSERT OR IGNORE INTO tool_usage(id,occurred_ns,kind,target_id,target_name,server,tool,task_id,project_id,task_name,module,run_id,status,source,detail)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		row.ID, row.OccurredNS, row.Kind, row.TargetID, row.TargetName, row.Server, row.Tool, row.TaskID, row.ProjectID, row.TaskName, row.Module, row.RunID, row.Status, row.Source, row.Detail)
	return err
}

func upsertToolUseTx(tx *sql.Tx, row toolUseRow) error {
	_, err := tx.Exec(`INSERT INTO tool_usage(id,occurred_ns,kind,target_id,target_name,server,tool,task_id,project_id,task_name,module,run_id,status,source,detail)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
		status=CASE WHEN excluded.status IN ('success','failure') THEN excluded.status ELSE tool_usage.status END,
		detail=CASE WHEN excluded.detail<>'' THEN excluded.detail ELSE tool_usage.detail END,
		target_name=CASE WHEN tool_usage.target_name='' THEN excluded.target_name ELSE tool_usage.target_name END`,
		row.ID, row.OccurredNS, row.Kind, row.TargetID, row.TargetName, row.Server, row.Tool, row.TaskID, row.ProjectID, row.TaskName, row.Module, row.RunID, row.Status, row.Source, row.Detail)
	return err
}

func validSkillID(value string) bool {
	if value == "" || value == runtimeEnvironmentSkillID {
		return false
	}
	for _, ch := range value {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_') {
			return false
		}
	}
	return true
}

func skillIDFromPath(value string) string {
	normalized := strings.ReplaceAll(strings.TrimSpace(value), "\\", "/")
	marker := ".agents/skills/"
	index := strings.Index(normalized, marker)
	if index < 0 {
		return ""
	}
	rest := normalized[index+len(marker):]
	parts := strings.Split(rest, "/")
	if len(parts) < 2 || !validSkillID(parts[0]) || parts[len(parts)-1] != "SKILL.md" {
		return ""
	}
	return parts[0]
}

// skillIDsFromCommand detects shell commands that read a Skill file directly
// (for example `cat .agents/skills/x/SKILL.md`) so those loads are counted even
// when the agent bypasses skill_load.
func skillIDsFromCommand(command string) []string {
	normalized := strings.ReplaceAll(command, "\\", "/")
	marker := ".agents/skills/"
	seen := map[string]bool{}
	out := []string{}
	for {
		index := strings.Index(normalized, marker)
		if index < 0 {
			break
		}
		normalized = normalized[index+len(marker):]
		id, rest, ok := strings.Cut(normalized, "/")
		if !ok || !validSkillID(id) || !strings.HasPrefix(rest, "SKILL.md") || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func mcpToolNameForPath(path string) string {
	rest := strings.TrimPrefix(path, "/api/internal/")
	if rest == path || rest == "" {
		return ""
	}
	group, action, ok := strings.Cut(rest, "/")
	if !ok || action == "" {
		return ""
	}
	action = strings.SplitN(action, "/", 2)[0]
	switch group {
	case "work":
		return action
	case "device-ui":
		return "device_ui_" + action
	case "probe":
		return "probe_server_" + action
	case "reverse":
		return "reverse_tool_" + action
	case "decompile":
		return "decompile_" + action
	case "blackboard", "traffic", "knowledge", "endpoint", "intel", "mcp":
		return group + "_" + action
	case "android":
		if action == "deeplinks" {
			return "android_deeplinks"
		}
	case "context":
		if action == "read" {
			return "task_context_read"
		}
	case "hypothesis":
		if action == "submit" {
			return "hypothesis_submit"
		}
	case "report":
		if action == "analysis" {
			return "report_analysis_put"
		}
		if action == "generate" {
			return "report_generate"
		}
	case "guard":
		if action == "review" {
			return "guard_audit_review"
		}
	}
	return strings.ReplaceAll(rest, "/", "_")
}

func (s *Store) registerToolStats(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tool-stats", func(w http.ResponseWriter, r *http.Request) {
		value, err := s.computeToolStats()
		respond(w, 200, value, err)
	})
}

func (s *Store) computeToolStats() (toolStatsResponse, error) {
	out := toolStatsResponse{GeneratedAt: now(), Skills: []toolStatSkill{}, MCPServers: []toolStatMCPServer{}, Recent: []toolStatRecent{}}
	err := s.transaction(func(tx *sql.Tx) error {
		catalogSkills, err := toolCatalogTx(tx, "runtime_skills")
		if err != nil {
			return err
		}
		catalogMCP, err := toolCatalogTx(tx, "runtime_mcp")
		if err != nil {
			return err
		}
		skills := map[string]*toolStatSkill{}
		for _, item := range catalogSkills {
			if item.ID == runtimeEnvironmentSkillID {
				continue
			}
			out.SkillConfigured++
			skills[item.ID] = &toolStatSkill{ID: item.ID, Name: item.Name, Configured: true, Enabled: item.Enabled}
		}
		out.SkillTotalUses, err = scanSkillStats(tx, skills)
		if err != nil {
			return err
		}
		for _, item := range skills {
			if item.Uses > 0 {
				out.SkillUsed++
			}
			out.Skills = append(out.Skills, *item)
		}
		sort.Slice(out.Skills, func(i, j int) bool {
			if out.Skills[i].Uses != out.Skills[j].Uses {
				return out.Skills[i].Uses > out.Skills[j].Uses
			}
			if out.Skills[i].Configured != out.Skills[j].Configured {
				return out.Skills[i].Configured
			}
			return out.Skills[i].Name < out.Skills[j].Name
		})

		servers := map[string]*toolStatMCPServer{}
		serverTools := map[string]map[string]*toolStatMCPTool{}
		for _, item := range catalogMCP {
			if item.ID == reservedIntelMCPID {
				continue
			}
			out.MCPConfigured++
			servers[item.ID] = &toolStatMCPServer{ID: item.ID, Name: item.Name, Configured: true, Enabled: item.Enabled, Tools: []toolStatMCPTool{}}
		}
		servers[reservedIntelMCPID] = &toolStatMCPServer{ID: reservedIntelMCPID, Name: "HydraRe 宿主 MCP", Host: true, Configured: true, Enabled: true, Tools: []toolStatMCPTool{}}
		if err = scanMCPStats(tx, servers, serverTools); err != nil {
			return err
		}
		for id, tools := range serverTools {
			server := servers[id]
			if server == nil {
				continue
			}
			for _, tool := range tools {
				server.Tools = append(server.Tools, *tool)
			}
			sort.Slice(server.Tools, func(i, j int) bool {
				if server.Tools[i].Uses != server.Tools[j].Uses {
					return server.Tools[i].Uses > server.Tools[j].Uses
				}
				return server.Tools[i].Tool < server.Tools[j].Tool
			})
		}
		for _, server := range servers {
			out.MCPTotalUses += server.Uses
			if server.Host {
				out.HostMCPTotalUses += server.Uses
			} else if server.Uses > 0 {
				out.MCPUsed++
			}
			out.MCPServers = append(out.MCPServers, *server)
		}
		out.ExternalMCPTotalUses = out.MCPTotalUses - out.HostMCPTotalUses
		sort.Slice(out.MCPServers, func(i, j int) bool {
			if out.MCPServers[i].Host != out.MCPServers[j].Host {
				return !out.MCPServers[i].Host
			}
			if out.MCPServers[i].Uses != out.MCPServers[j].Uses {
				return out.MCPServers[i].Uses > out.MCPServers[j].Uses
			}
			return out.MCPServers[i].Name < out.MCPServers[j].Name
		})
		out.Recent, err = scanRecentToolUsage(tx)
		return err
	})
	return out, err
}

func toolCatalogTx(tx *sql.Tx, kind string) ([]toolCatalogItem, error) {
	rows, err := tx.Query("SELECT id,coalesce(json_extract(body,'$.id'),''),coalesce(json_extract(body,'$.name'),''),coalesce(json_extract(body,'$.enabled'),1) FROM records WHERE kind=?", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []toolCatalogItem{}
	for rows.Next() {
		var recordID, id, name string
		var enabled int
		if err = rows.Scan(&recordID, &id, &name, &enabled); err != nil {
			return nil, err
		}
		if id == "" {
			id = strings.TrimPrefix(recordID, kind+":")
		}
		if id == "" {
			continue
		}
		items = append(items, toolCatalogItem{ID: id, Name: name, Enabled: enabled != 0})
	}
	return items, rows.Err()
}

func scanSkillStats(tx *sql.Tx, skills map[string]*toolStatSkill) (int64, error) {
	rows, err := tx.Query(`SELECT target_id,max(target_name),count(*),coalesce(sum(CASE WHEN status IN ('success','loaded','completed') THEN 1 ELSE 0 END),0),count(DISTINCT CASE WHEN task_id<>'' THEN task_id END),max(occurred_ns)
		FROM tool_usage WHERE kind='skill' GROUP BY target_id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var total int64
	for rows.Next() {
		var id, name string
		var uses, success, tasks, last int64
		if err = rows.Scan(&id, &name, &uses, &success, &tasks, &last); err != nil {
			return 0, err
		}
		if id == "" {
			continue
		}
		entry := skills[id]
		if entry == nil {
			if name == "" {
				name = id
			}
			entry = &toolStatSkill{ID: id, Name: name}
			skills[id] = entry
		}
		if entry.Name == "" || entry.Name == id {
			entry.Name = name
		}
		entry.Uses, entry.Success, entry.Tasks, entry.LastUsedAt = uses, success, tasks, nsToStamp(last)
		total += uses
	}
	return total, rows.Err()
}

func scanMCPStats(tx *sql.Tx, servers map[string]*toolStatMCPServer, serverTools map[string]map[string]*toolStatMCPTool) error {
	totals, err := tx.Query(`SELECT server,count(*),coalesce(sum(CASE WHEN status='success' THEN 1 ELSE 0 END),0),count(DISTINCT CASE WHEN task_id<>'' THEN task_id END),max(occurred_ns)
		FROM tool_usage WHERE kind='mcp' GROUP BY server`)
	if err != nil {
		return err
	}
	for totals.Next() {
		var serverID string
		var uses, success, tasks, last int64
		if err = totals.Scan(&serverID, &uses, &success, &tasks, &last); err != nil {
			totals.Close()
			return err
		}
		if serverID == "" {
			continue
		}
		server := servers[serverID]
		if server == nil {
			server = &toolStatMCPServer{ID: serverID, Name: serverID, Tools: []toolStatMCPTool{}}
			servers[serverID] = server
		}
		server.Uses, server.Success, server.Tasks, server.LastUsedAt = uses, success, tasks, nsToStamp(last)
	}
	if err = totals.Err(); err != nil {
		totals.Close()
		return err
	}
	totals.Close()

	tools, err := tx.Query(`SELECT server,tool,count(*),coalesce(sum(CASE WHEN status='success' THEN 1 ELSE 0 END),0),count(DISTINCT CASE WHEN task_id<>'' THEN task_id END),max(occurred_ns)
		FROM tool_usage WHERE kind='mcp' GROUP BY server,tool`)
	if err != nil {
		return err
	}
	defer tools.Close()
	for tools.Next() {
		var serverID, toolName string
		var uses, success, tasks, last int64
		if err = tools.Scan(&serverID, &toolName, &uses, &success, &tasks, &last); err != nil {
			return err
		}
		if serverID == "" || toolName == "" {
			continue
		}
		if serverTools[serverID] == nil {
			serverTools[serverID] = map[string]*toolStatMCPTool{}
		}
		serverTools[serverID][toolName] = &toolStatMCPTool{Tool: toolName, Name: toolName, Uses: uses, Success: success, Tasks: tasks, LastUsedAt: nsToStamp(last)}
	}
	return tools.Err()
}

func scanRecentToolUsage(tx *sql.Tx) ([]toolStatRecent, error) {
	rows, err := tx.Query(`SELECT id,occurred_ns,kind,coalesce(nullif(target_name,''),target_id),server,tool,task_id,task_name,module,status,source
		FROM tool_usage ORDER BY occurred_ns DESC,id DESC LIMIT 60`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []toolStatRecent{}
	for rows.Next() {
		var entry toolStatRecent
		if err = rows.Scan(&entry.ID, &entry.OccurredNS, &entry.Kind, &entry.Name, &entry.Server, &entry.Tool, &entry.TaskID, &entry.TaskName, &entry.Module, &entry.Status, &entry.Source); err != nil {
			return nil, err
		}
		entry.Time = nsToStamp(entry.OccurredNS)
		out = append(out, entry)
	}
	return out, rows.Err()
}
