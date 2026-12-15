package runner

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNestedProcessWithCleanEnvironment(t *testing.T) {
	switch runtime.GOOS {
	case "linux", "darwin", "windows":
	default:
		t.Skip("native parent lookup is unavailable")
	}
	if os.Getenv("CLAI_TEST_NESTED") == "child" {
		if !InsideCLAI() {
			t.Fatal("lost the live parent after clearing the environment")
		}
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	unregister, err := RegisterExecution()
	if err != nil {
		t.Fatal(err)
	}
	defer unregister()
	// The two binaries share neither a basename nor an inherited flag.
	renamed := filepath.Join(t.TempDir(), "an-unrelated-long-command-name.exe")
	src, err := os.Open(executable)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(renamed, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	child := exec.CommandContext(t.Context(), renamed, "-test.run=^TestNestedProcessWithCleanEnvironment$")
	child.Env = []string{"CLAI_TEST_NESTED=child"}
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("child failed: %v: %s", err, out)
	}
}

func TestAncestorGuardEndsWithLiveParent(t *testing.T) {
	processes := map[int]processInfo{
		3: {2, 30},
		2: {1, 20},
		1: {0, 10},
	}
	lookup := func(pid int) processInfo { return processes[pid] }
	active := func(pid int, _ uint64) bool { return pid == 1 }
	if !hasCLAIParent(3, lookup, active) {
		t.Fatal("nested request through script was allowed")
	}
	processes[1] = processInfo{started: 25}
	if hasCLAIParent(3, lookup, active) {
		t.Fatal("a recycled creator PID was treated as an ancestor")
	}
	processes[2] = processInfo{1, 40}
	if hasCLAIParent(3, lookup, func(pid int, _ uint64) bool { return pid == 2 }) {
		t.Fatal("a recycled immediate parent PID was treated as an ancestor")
	}
	processes[2] = processInfo{0, 20}
	t.Setenv("CLAI_AGENT_CHILD", "1")
	if hasCLAIParent(3, lookup, active) {
		t.Fatal("inherited state blocked a detached shell after CLAI exited")
	}
}

func TestRegistrationRequiresAnObservableStartTime(t *testing.T) {
	switch runtime.GOOS {
	case "linux", "darwin", "windows":
	default:
		t.Skip("native process registration is unavailable")
	}
	release, err := registerExecution(func(int) processInfo { return processInfo{} })
	if release != nil {
		release()
	}
	if err == nil {
		t.Fatal("registered a marker that a nested request could never detect")
	}
}
