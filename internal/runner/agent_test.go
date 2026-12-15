package runner

import (
	"os"
	"os/exec"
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
	child := exec.CommandContext(t.Context(), executable, "-test.run=^TestNestedProcessWithCleanEnvironment$")
	child.Env = []string{"CLAI_TEST_NESTED=child"}
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("child failed: %v: %s", err, out)
	}
}

func TestAncestorGuardEndsWithLiveParent(t *testing.T) {
	processes := map[int]processInfo{
		3: {2, "bash"},
		2: {1, "script"},
		1: {0, "clai"},
	}
	lookup := func(pid int) processInfo { return processes[pid] }
	if !hasCLAIParent(3, "alias", lookup) {
		t.Fatal("nested request through script was allowed")
	}
	delete(processes, 1)
	t.Setenv("CLAI_AGENT_CHILD", "1")
	if hasCLAIParent(3, "clai", lookup) {
		t.Fatal("inherited state blocked a detached shell after CLAI exited")
	}
}
