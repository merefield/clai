package runner

import (
	"os"
	"path/filepath"
	"strings"
)

const NestedAgentError = "nested CLAI requests are disabled"

type processInfo struct {
	parent int
	name   string
}

// InsideCLAI checks live ancestors before the CLI opens config or history.
// A script may clear its environment or invoke CLAI under another name. No
// inherited flags can leak into a detached session after the parent exits.
func InsideCLAI() bool {
	executable, _ := os.Executable()
	return hasCLAIParent(os.Getppid(), filepath.Base(executable), processLookup())
}

func hasCLAIParent(pid int, executable string, lookup func(int) processInfo) bool {
	// Bound the walk in case a platform reports a stale or cyclic parent ID.
	for depth := 0; pid > 0 && depth < 128; depth++ {
		p := lookup(pid)
		if p.name != "" && (strings.EqualFold(p.name, executable) || strings.EqualFold(p.name, "clai") || strings.EqualFold(p.name, "clai.exe")) {
			return true
		}
		pid = p.parent
	}
	return false
}
