package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"hydrare/internal/intelmcp"
)

// TestMain keeps platform tests hermetic and fast. Tool discovery walks every
// PATH entry; on developer machines with long PATHs (many SDK/JDK dirs) that
// turns one test into hundreds of thousands of stat calls and can exhaust the
// package timeout. Tests that need a specific executable should pass it
// explicitly or set HYDRARE_TEST_FULL_PATH=1.
func TestMain(m *testing.M) {
	// OMP's hydrare_intel stdio bridge launches os.Executable() with this
	// argument. The test binary must answer it as an MCP server instead of
	// starting a recursive copy of the test suite.
	if len(os.Args) > 1 && os.Args[1] == "mcp-intel" {
		if err := intelmcp.Serve(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if os.Getenv("HYDRARE_TEST_FULL_PATH") != "1" {
		_ = os.Setenv("PATH", testPath())
	}
	os.Exit(m.Run())
}

func testPath() string {
	if runtime.GOOS == "windows" {
		root := os.Getenv("SystemRoot")
		if root == "" {
			root = `C:\Windows`
		}
		return filepath.Join(root, "System32") + ";" +
			root + ";" +
			filepath.Join(root, "System32", "Wbem") + ";" +
			filepath.Join(root, "System32", "WindowsPowerShell", "v1.0")
	}
	return "/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"
}
