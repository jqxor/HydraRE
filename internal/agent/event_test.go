package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"hydrare/internal/agent/contract"
)

func TestLifecycleEventsFollowTurnShape(t *testing.T) {
	step := 0
	p := modelFunc(func(ctx context.Context, r contract.Request, delta func(string) error) (contract.Response, error) {
		step++
		if step == 1 {
			return contract.Response{Calls: []contract.Call{{ID: "read", Name: "workspace_read", Arguments: json.RawMessage(`{"path":"input.txt"}`)}}}, nil
		}
		return contract.Response{Text: "done"}, nil
	})
	s := testSpec(t, p)
	if err := os.WriteFile(filepath.Join(s.Workspace, "input.txt"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	var events []Event
	s.Events = func(event Event) { events = append(events, event) }
	if _, err := Run(context.Background(), s, Callbacks{}); err != nil {
		t.Fatal(err)
	}
	kinds := make([]string, 0, len(events))
	for _, event := range events {
		kinds = append(kinds, event.Type)
	}
	for _, required := range []string{EventAgentStart, EventTurnStart, EventMessageStart, EventMessageEnd, EventToolExecutionStart, EventToolExecutionEnd, EventTurnEnd, EventAgentEnd} {
		index := -1
		for i, kind := range kinds {
			if kind == required {
				index = i
				break
			}
		}
		if index < 0 {
			t.Fatalf("missing %s in %v", required, kinds)
		}
	}
	if kinds[len(kinds)-1] != EventAgentEnd {
		t.Fatalf("agent_end is not the final event: %v", kinds)
	}
	for _, event := range events {
		if event.ThreadID != s.ThreadID || event.TurnID == "" {
			t.Fatalf("event lost its session identity: %+v", event)
		}
	}
}
