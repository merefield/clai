package runner

import (
	"fmt"
	"os"
	"runtime"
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

// InsideCLAI checks for a live parent before opening config or history.
// Read-only invocations never need to create a marker themselves.
func InsideCLAI() bool {
	return hasCLAIParent(os.Getpid(), processLookup(), activeRequest)
}

// RegisterExecution is called only when an approved command is about to run.
func RegisterExecution() (func(), error) {
	return registerExecution(processLookup())
}

func registerExecution(lookup func(int) processInfo) (func(), error) {
	pid := os.Getpid()
	started := lookup(pid).started
	// The ancestor walk deliberately ignores missing timestamps. A marker
	// with one would report success but could never be recognised.
	if started == 0 && (runtime.GOOS == "linux" || runtime.GOOS == "darwin" || runtime.GOOS == "windows") {
		return nil, fmt.Errorf("cannot run command without CLAI recursion protection: process start time unavailable")
	}
	release, err := registerRequest(requestID(pid, started))
	if err != nil {
		return nil, fmt.Errorf("cannot run command without CLAI recursion protection: %w", err)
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
