package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultPathsFollowBinaryRegardlessOfWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "go.mod"), []byte("module hydrare\n"), 0600)
	executable := filepath.Join(root, "bin", "hydrare")
	for _, cwd := range []string{root, filepath.Dir(root), filepath.Join(root, "bin"), t.TempDir()} {
		paths, err := resolveRuntimePaths(cwd, executable, "", "", "")
		if err != nil || paths.Data != filepath.Join(root, "work") || paths.Web != filepath.Join(root, "web", "dist") {
			t.Fatal(cwd, paths, err)
		}
	}
}

func TestDevelopmentAndExplicitDirectoryOverrides(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "go.mod"), []byte("module hydrare\n"), 0600)
	cwd := t.TempDir()
	source := filepath.Join(root, "cmd", "hydrare", "main.go")
	paths, err := resolveRuntimePaths(cwd, "/tmp/go-build123/b001/exe/hydrare", source, "", "")
	if err != nil || paths.Data != filepath.Join(root, "work") {
		t.Fatal(paths, err)
	}
	paths, err = resolveRuntimePaths(cwd, filepath.Join(root, "bin", "hydrare"), source, "custom-data", "custom-web")
	if err != nil || paths.Data != filepath.Join(cwd, "custom-data") || paths.Web != filepath.Join(cwd, "custom-web") {
		t.Fatal(paths, err)
	}
	paths, err = resolveRuntimePaths(cwd, filepath.Join(root, "bin", "hydrare"), source, cwd, root)
	if err != nil || paths.Data != cwd || paths.Web != root {
		t.Fatal(paths, err)
	}
}
