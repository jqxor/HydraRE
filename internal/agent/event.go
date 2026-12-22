package agent

import "time"

// Event is the normalized lifecycle stream a host can consume without
// depending on the engine's internal callbacks. It mirrors the Pi turn shape:
// agent → turn → message/tool → turn end → agent end.
type Event struct {
	Type     string
	ThreadID string
	TurnID   string
	ItemID   string
	Tool     string
	Status   string
	Time     time.Time
	Data     any
}

const (
	EventAgentStart          = "agent_start"
	EventAgentEnd            = "agent_end"
	EventTurnStart           = "turn_start"
	EventTurnEnd             = "turn_end"
	EventMessageStart        = "message_start"
	EventMessageEnd          = "message_end"
	EventToolExecutionStart  = "tool_execution_start"
	EventToolExecutionEnd    = "tool_execution_end"
	EventSubagentStart       = "subagent_start"
	EventSubagentEnd         = "subagent_end"
	EventContextCompacted    = "context_compacted"
	EventCorrectionRequested = "correction_requested"
)

func (e *engine) emitEvent(kind, itemID, tool, status string, data any) {
	if e.spec.Events == nil {
		return
	}
	e.spec.Events(Event{
		Type: kind, ThreadID: e.state.ID, TurnID: e.state.TurnID, ItemID: itemID,
		Tool: tool, Status: status, Time: time.Now(), Data: data,
	})
}
