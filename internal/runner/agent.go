package runner

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

const NestedAgentError = "nested CLAI requests are disabled"

type processInfo struct {
	parent  int
	started uint64
}

// Include the process start time so a recycled PID never shares a name
// with a previous request, including one that crashed without cleanup.
func requestID(pid int, started uint64) string {
	return "clai-request-" + strconv.Itoa(pid) + "-" + strconv.FormatUint(started, 16)
}

// RegisterRequest checks the live process tree before opening config or
// history. A script may clear its environment or use a renamed executable.
// No flags can leak into a detached session after the parent exits.
func RegisterRequest() (func(), error) {
	pid := os.Getpid()
	lookup := processLookup()
	if hasCLAIParent(pid, lookup, activeRequest) {
		return nil, errors.New(NestedAgentError)
	}
	release, err := registerRequest(requestID(pid, lookup(pid).started))
	if err != nil {
		return nil, fmt.Errorf("register active CLAI request: %w", err)
	}
	return release, nil
}

func hasCLAIParent(pid int, lookup func(int) processInfo, active func(int, uint64) bool) bool {
	child := lookup(pid)
	// Bound the walk in case a platform reports a stale or cyclic parent ID.
	for depth := 0; child.parent > 0 && depth < 128; depth++ {
		parent := lookup(child.parent)
		if parent.started == 0 || parent.started > child.started {
			break // The creator exited and its PID has since been reused.
		}
		if active(child.parent, parent.started) {
			return true
		}
		child = parent
	}
	return false
}
