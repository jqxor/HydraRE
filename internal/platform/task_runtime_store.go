package platform

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// Task runtime snapshots freeze the whole enabled Skill catalog. Their text is
// several megabytes and identical across repeated saves, while every command,
// subagent event or heartbeat rewrites the task JSON. Keeping that blob inside
// records.body made each event write ~7 MiB (and blocked the OMP RPC reader long
// enough to hit its 128 MiB output-spool abort). Store Skill bodies once in a
// side record and hydrate them transparently on read.
const (
	taskRuntimeBlobKind = "task_runtime_blobs"
	taskRuntimeMetaKind = "task_runtime_meta"
)

type taskSkillBlobs struct {
	Runtime    []RuntimeItem `json:"runtime,omitempty"`
	Client     []RuntimeItem `json:"client,omitempty"`
	Validation []RuntimeItem `json:"validation,omitempty"`
}

func taskRuntimeBlobID(taskID string) string { return "taskruntime:" + taskID }
func taskRuntimeMetaID(taskID string) string { return "taskruntimemeta:" + taskID }

// stripTaskSkillContent returns a copy of task with Skill bodies removed from
// its runtime bundles, plus the extracted original slices. changed is false
// when the task carries no inline skill bodies (already stripped/legacy-free),
// in which case callers must preserve any existing side blob.
func stripTaskSkillContent(task Task) (Task, *taskSkillBlobs, bool) {
	blobs := &taskSkillBlobs{}
	changed := false
	strip := func(bundle *RuntimeBundle) (*RuntimeBundle, []RuntimeItem) {
		if bundle == nil || len(bundle.Skills) == 0 {
			return bundle, nil
		}
		hasContent := false
		for _, skill := range bundle.Skills {
			if skill.Content != "" || len(skill.Files) > 0 {
				hasContent = true
				break
			}
		}
		if !hasContent {
			return bundle, nil
		}
		kept := make([]RuntimeItem, len(bundle.Skills))
		copy(kept, bundle.Skills)
		lean := make([]RuntimeItem, len(bundle.Skills))
		copy(lean, bundle.Skills)
		for i := range lean {
			lean[i].Content, lean[i].Files = "", nil
		}
		clone := *bundle
		clone.Skills = lean
		return &clone, kept
	}
	out := task
	if nb, skills := strip(task.Runtime); skills != nil {
		out.Runtime, blobs.Runtime, changed = nb, skills, true
	}
	if nb, skills := strip(task.ClientRuntime); skills != nil {
		out.ClientRuntime, blobs.Client, changed = nb, skills, true
	}
	if nb, skills := strip(task.ValidationRuntime); skills != nil {
		out.ValidationRuntime, blobs.Validation, changed = nb, skills, true
	}
	return out, blobs, changed
}

func writeTaskSkillBlobsTx(tx *sql.Tx, taskID string, blobs *taskSkillBlobs) error {
	raw, err := json.Marshal(blobs)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	var current string
	err = tx.QueryRow("SELECT cast(body as text) FROM records WHERE id=? AND kind=?", taskRuntimeMetaID(taskID), taskRuntimeMetaKind).Scan(&current)
	if err == nil && current == digest {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err = tx.Exec("INSERT INTO records(id,kind,body) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET kind=excluded.kind,body=excluded.body", taskRuntimeBlobID(taskID), taskRuntimeBlobKind, raw); err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO records(id,kind,body) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET kind=excluded.kind,body=excluded.body", taskRuntimeMetaID(taskID), taskRuntimeMetaKind, []byte(digest))
	return err
}

func hydrateTaskRuntime(tx *sql.Tx, task *Task) {
	if task == nil || task.ID == "" {
		return
	}
	var raw []byte
	err := tx.QueryRow("SELECT body FROM records WHERE id=? AND kind=?", taskRuntimeBlobID(task.ID), taskRuntimeBlobKind).Scan(&raw)
	if err != nil {
		return
	}
	var blobs taskSkillBlobs
	if json.Unmarshal(raw, &blobs) != nil {
		return
	}
	if task.Runtime != nil && len(blobs.Runtime) > 0 {
		task.Runtime.Skills = blobs.Runtime
	}
	if task.ClientRuntime != nil && len(blobs.Client) > 0 {
		task.ClientRuntime.Skills = blobs.Client
	}
	if task.ValidationRuntime != nil && len(blobs.Validation) > 0 {
		task.ValidationRuntime.Skills = blobs.Validation
	}
}
