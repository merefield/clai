package app

import "testing"

func TestRecursionPreflightUsesBashCommandPositions(t *testing.T) {
	for _, command := range []string{
		"grep -E 'agent|clai' README.md",
		"GOCACHE=/tmp/clai go test ./...",
		"env GOCACHE=/tmp/clai go test ./...",
		"command -v clai", "command -pV clai", "command -V /usr/local/bin/clai",
		"cat <<'EOF'\nclai config --help\nEOF",
		"echo 'run this; clai config --help'", "echo ignored # clai",
		"sudo -u clai id", "exec -a clai printf ok",
	} {
		if _, err := checkAgentCommand(command); err != nil {
			t.Errorf("blocked data or a lookup in %q", command)
		}
	}
	for _, command := range []string{
		"clai config --help", "pwd && /usr/local/bin/clai config --help",
		"env -u CLAI_AGENT_CHILD clai --execute 'make build'", "env -i clai agent test",
		"X=1 command -- 'clai' test", "sudo -u root env -C /tmp \"/opt/dir with spaces/clai\" test",
		"echo \"$(clai example)\"", "true | clai.exe task", "echo a; cl'ai' request",
	} {
		if _, err := checkAgentCommand(command); err == nil {
			t.Errorf("missed a nested invocation in %q", command)
		}
	}
}
