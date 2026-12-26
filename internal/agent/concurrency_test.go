package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"hydrare/internal/agent/contract"
	"hydrare/internal/agent/lifecycle"
	"hydrare/internal/agent/scheduler"
	"hydrare/internal/agent/tool"
	"hydrare/internal/storage"
)

func TestParallelLaneAllowsConcurrentExternalToolCalls(t *testing.T) {
	root := t.TempDir()
	db, err := storage.Open(filepath.Join(root, "agent.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	g := &team{
		resources: scheduler.NewResources(), life: lifecycle.New(ctx), budget: &delegationBudget{},
		models: scheduler.New(2), reads: scheduler.New(2), writes: scheduler.New(1), parallel: scheduler.New(2),
		grace: time.Second, maxChildren: 4, children: map[string]*child{},
	}
	e := &engine{
		spec:  Spec{Workspace: root, GuardDisabled: true, Env: []string{}},
		state: contract.State{ID: "session_parallel", Phase: "executing_tools"},
		store: db,
		team:  g,
		tools: map[string]runtimeTool{},
	}
	started := make(chan string, 2)
	release := make(chan struct{})
	finished := make(chan string, 2)
	for _, name := range []string{"tool_a", "tool_b"} {
		name := name
		e.tools[name] = runtimeTool{
			definition: contract.Tool{Name: name, Schema: tool.Object(map[string]any{})},
			lane:       laneParallel,
			run: func(context.Context, contract.Call) (contract.ToolResult, error) {
				started <- name
				<-release
				finished <- name
				return contract.ToolResult{Text: name}, nil
			},
		}
	}
	errs := make(chan error, 2)
	for _, name := range []string{"tool_a", "tool_b"} {
		name := name
		go func() {
			_, err := e.execute(ctx, contract.Call{ID: "call_" + name, Name: name, Arguments: json.RawMessage(`{}`)})
			errs <- err
		}()
	}
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("parallel-lane tools did not start concurrently")
		}
	}
	close(release)
	for i := 0; i < 2; i++ {
		select {
		case <-finished:
		case <-ctx.Done():
			t.Fatal("parallel-lane tools did not finish")
		}
	}
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}

func TestWriteLaneStillSerializesWorkspaceMutations(t *testing.T) {
	root := t.TempDir()
	db, err := storage.Open(filepath.Join(root, "agent.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	g := &team{
		resources: scheduler.NewResources(), life: lifecycle.New(ctx), budget: &delegationBudget{},
		models: scheduler.New(2), reads: scheduler.New(2), writes: scheduler.New(1), parallel: scheduler.New(2),
		grace: time.Second, maxChildren: 4, children: map[string]*child{},
	}
	e := &engine{
		spec:  Spec{Workspace: root, GuardDisabled: true, Env: []string{}},
		state: contract.State{ID: "session_writes", Phase: "executing_tools"},
		store: db, team: g, tools: map[string]runtimeTool{},
	}
	started := make(chan string, 2)
	release := make(chan struct{}, 2)
	for _, name := range []string{"write_a", "write_b"} {
		name := name
		e.tools[name] = runtimeTool{
			definition: contract.Tool{Name: name, Schema: tool.Object(map[string]any{})},
			lane:       laneWrite,
			run: func(context.Context, contract.Call) (contract.ToolResult, error) {
				started <- name
				<-release
				return contract.ToolResult{Text: name}, nil
			},
		}
	}
	errs := make(chan error, 2)
	go func() {
		_, err := e.execute(ctx, contract.Call{ID: "call_a", Name: "write_a", Arguments: json.RawMessage(`{}`)})
		errs <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("first write did not start")
	}
	go func() {
		_, err := e.execute(ctx, contract.Call{ID: "call_b", Name: "write_b", Arguments: json.RawMessage(`{}`)})
		errs <- err
	}()
	select {
	case name := <-started:
		t.Fatalf("write lane allowed concurrent mutation: %s", name)
	case <-time.After(150 * time.Millisecond):
	}
	release <- struct{}{}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("second write did not start after first released")
	}
	release <- struct{}{}
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}
