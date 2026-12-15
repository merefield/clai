//go:build !windows && !darwin && !linux

package runner

// Platforms without a native process lookup retain the Bash preflight check.
func processLookup() func(int) processInfo {
	return func(int) processInfo { return processInfo{} }
}
