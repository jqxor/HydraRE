package platform

import (
	"database/sql"
	"testing"
	"time"

	"hydrare/internal/localtime"
)

func TestQueuedRetryWaitsForBackoffThenDispatches(t *testing.T) {
	store := testStore(t)
	task := runtimeTask(t, store, testProject(t, store))
	if _, err := store.Action(task.ID, "start"); err != nil {
		t.Fatal(err)
	}
	key := task.ID + "_backend"
	var retryAt string
	if err := store.transaction(func(tx *sql.Tx) error {
		entry, err := get[QueueEntry](tx, moduleQueueKind, key)
		if err != nil {
			return err
		}
		entry.Status, entry.RetryCount = "queued", 1
		entry.RetryAt = localtime.StampAt(time.Now().Add(time.Minute))
		entry.DispatchReason = "模型服务暂不可用，自动重试（不暂停任务）"
		retryAt = entry.RetryAt
		if err = save(tx, moduleQueueKind, key, entry); err != nil {
			return err
		}
		current, err := get[Task](tx, "task", task.ID)
		if err != nil {
			return err
		}
		setTaskStatus(&current, "queued")
		return save(tx, "task", task.ID, current)
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Advance(); err != nil {
		t.Fatal(err)
	}
	if err := store.transaction(func(tx *sql.Tx) error {
		entry, err := get[QueueEntry](tx, moduleQueueKind, key)
		if err != nil {
			return err
		}
		if entry.Status != "queued" || entry.RetryAt != retryAt || entry.RetryCount != 1 {
			t.Fatalf("backoff window was not respected: %+v", entry)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.transaction(func(tx *sql.Tx) error {
		entry, err := get[QueueEntry](tx, moduleQueueKind, key)
		if err != nil {
			return err
		}
		entry.RetryAt = localtime.StampAt(time.Now().Add(-time.Second))
		return save(tx, moduleQueueKind, key, entry)
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Advance(); err != nil {
		t.Fatal(err)
	}
	if err := store.transaction(func(tx *sql.Tx) error {
		entry, err := get[QueueEntry](tx, moduleQueueKind, key)
		if err != nil {
			return err
		}
		if entry.Status != "running" || entry.RetryAt != "" {
			t.Fatalf("retry was not dispatched after backoff: %+v", entry)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
