package appidentity

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnvironmentAndSessionDirectory(t *testing.T) {
	t.Setenv("HYDRARE_ADDR", "current")
	if Env("HYDRARE_ADDR") != "current" {
		t.Fatal("configuration environment variable not read")
	}
	t.Setenv("HYDRARE_ADDR", "")
	if Env("HYDRARE_ADDR") != "" {
		t.Fatal("empty environment variable returned a value")
	}
	root := t.TempDir()
	if AgentDirectory(root) != ".hydrare-agent" {
		t.Fatal("wrong session directory")
	}
	sessionDir := filepath.Join(root, ".hydrare-agent")
	if err := os.Mkdir(sessionDir, 0700); err != nil {
		t.Fatal(err)
	}
	if AgentHome(root) != sessionDir {
		t.Fatal("session home does not match the session directory")
	}
}
