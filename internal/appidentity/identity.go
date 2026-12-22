package appidentity

import (
	"os"
	"path/filepath"
)

// Env reads one HydraRe environment variable. Unprefixed keys are passed
// through unchanged so callers can use the same accessor for every setting.
func Env(key string) string {
	return os.Getenv(key)
}

// AgentDirectory is the per-task runtime directory. It is intentionally
// distinct from the task's visible artifacts and cannot be read by file tools.
func AgentDirectory(workspace string) string {
	return ".hydrare-agent"
}

func AgentHome(workspace string) string { return filepath.Join(workspace, AgentDirectory(workspace)) }
