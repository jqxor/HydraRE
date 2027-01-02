package platform

import (
	"database/sql"
	"encoding/json"
	"testing"
)

func TestQueueCancelRemovesTaskFromBoard(t *testing.T) {
	s := testStore(t)
	p := testProject(t, s)
	draft := queuePlanTask(t, s, p, "device-a", "backend")
	blocked := queuePlanTask(t, s, p, "device-b", "backend")
	if err := s.transaction(func(tx *sql.Tx) error {
		current, err := get[Task](tx, "task", blocked.ID)
		if err != nil {
			return err
		}
		current.Status = "blocked"
		return save(tx, "task", current.ID, current)
	}); err != nil {
		t.Fatal(err)
	}
	q, err := s.TaskQueue()
	if err != nil || len(q.Available) != 2 {
		t.Fatalf("initial queue = %+v, err=%v", q, err)
	}
	h := testHandler(t, s)
	for _, id := range []string{draft.ID, blocked.ID} {
		response := call(h, "POST", "/api/queue/tasks/"+id+"/cancel", "{}")
		if response.Code != 200 {
			t.Fatal(response.Code, response.Body.String())
		}
		if err := json.Unmarshal(response.Body.Bytes(), &q); err != nil {
			t.Fatal(err)
		}
		for _, entry := range q.Available {
			if entry.TaskID == id {
				t.Fatalf("cancelled task %s still occupies queue: %+v", id, q)
			}
		}
	}
	if len(q.Available) != 0 {
		t.Fatalf("cancelled tasks remain in shelf: %+v", q.Available)
	}
	raw, err := s.Queue()
	if err != nil || len(raw.Available) != 0 {
		t.Fatalf("legacy queue still lists cancelled tasks: %+v, err=%v", raw, err)
	}
}
