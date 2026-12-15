package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/merefield/clai/internal/runner"
)

func localCommand(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	cmd := newRootCommand(t.Context())
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestNestedConfigCommandsStillStopTheAgent(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("native parent lookup is unavailable")
	}
	if os.Getenv("CLAI_TEST_CONFIG_CHILD") == "1" {
		for _, arg := range []string{"--help", "show"} {
			out, err := localCommand(t, "config", arg)
			if err == nil || err.Error() != runner.NestedAgentError || out != "" {
				t.Errorf("nested config %s was not blocked: %v", arg, err)
			}
		}
		return
	}
	release, err := runner.RegisterExecution()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestNestedConfigCommandsStillStopTheAgent$")
	child.Env = []string{"CLAI_TEST_CONFIG_CHILD=1"}
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("nested command failed: %v\n%s", err, out)
	}
}

func TestConfigHelpRequiresNoStartup(t *testing.T) {
	// Neither path is readable as a regular file.
	dir := t.TempDir()
	t.Setenv("CLAI_CONFIG", dir)
	t.Setenv("CLAI_HISTORY", dir)
	for _, args := range [][]string{
		{"config"}, {"config", "--help"}, {"config", "-h"}, {"config", "help"}, {"config", "show", "--help"},
	} {
		out, err := localCommand(t, args...)
		if err != nil || !strings.Contains(out, "clai config show") || !strings.Contains(out, "agent_max_actions") {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	for _, args := range [][]string{{"config", "set", "secret"}, {"config", "show", "--verbose"}} {
		out, err := localCommand(t, args...)
		if err == nil || !strings.Contains(err.Error(), "usage: clai config") || strings.Contains(err.Error(), "secret") || out != "" {
			t.Fatalf("unexpected handling of %v: %v\n%s", args, err, out)
		}
	}
	if _, err := localCommand(t, "config", "show"); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("invalid config looked like defaults: %v", err)
	}
}

func TestConfigShowIsReadOnlyWithoutAKey(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	path := filepath.Join(dir, "clai.cfg")
	t.Setenv("CLAI_CONFIG", path)
	t.Setenv("CLAI_HISTORY", filepath.Join(dir, "history.json"))
	out, err := localCommand(t, "config", "show")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{path, "defaults", "Not set", "confirm every command", "10 actions per task", "Ask before starting"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %q", want, out)
		}
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("inspection created files: %v", err)
	}
}

func TestConfigShowOpenAIDecisions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "decisions.cfg")
	t.Setenv("CLAI_CONFIG", path)
	settings := "key=secret-main\nmodel=gpt-6.2-sol\nsystem_one_key=secret-jev\ndecision_provider=openai\n"
	for _, tc := range []struct{ extra, want string }{
		{"", "Reuses main OpenAI key"},
		{"openai_decisions_key=secret-service\n", "Separate OpenAI key"},
		{"api=http://localhost:11434/api/chat\n", "openai_decisions_key"},
		{"decision_provider=secret-misspelling\n", "Invalid decision_provider"},
	} {
		if err := os.WriteFile(path, []byte(settings+tc.extra), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := localCommand(t, "config", "show")
		if err != nil || !strings.Contains(out, tc.want) || strings.Contains(out, "secret") || strings.Contains(out, "api.typesafe.ai") {
			t.Fatalf("wrong decision provider details or a private value was exposed: %v", err)
		}
		if tc.extra == "" && (!strings.Contains(out, "OpenAI Decisions · api.openai.com") || !strings.Contains(out, "gpt-6-luna") || !strings.Contains(out, "gpt-6.2-sol")) {
			t.Fatal("main model and decision model must be distinguished")
		}
	}
}

func TestConfigShowDisplaysEffectivePolicyAndKeepsSecretsPrivate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "alternate.cfg")
	history := filepath.Join(dir, "history.json")
	t.Setenv("CLAI_CONFIG", path)
	t.Setenv("CLAI_HISTORY", history)
	const settings = "key=secret-main\napi=https://user:secret-login@api.openai.com/secret-path/chat/completions?token=secret-query#secret-fragment\n" +
		"model=gpt-6.2-sol\nsystem_one_api=https://audit.example:8443/secret-audit\nsystem_one_key=secret-auditor\n" +
		"risk_appetite=2\nagent_appetite=1\nagent_auto_offer=false\nagent_max_actions=1\nconfirm_dangerous_commands=false\n" +
		"exec_query=secret-prompt\nunknown=secret-custom\nuse_tools=true\n"
	if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(history, []byte("secret-invalid-history"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := localCommand(t, "config", "show")
	if err != nil || strings.Contains(out, "secret") || strings.Contains(out, "\x1b") {
		t.Fatalf("unexpected output: %v\n%q", err, out)
	}
	for _, want := range []string{path, "api.openai.com", "gpt-6.2-sol", "audit.example:8443", "auto-run green and amber",
		"Confirm once", "Start and share results automatically", "1 action per task", "switch to the Responses API"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %q", want, out)
		}
	}
	if data, err := os.ReadFile(history); err != nil || string(data) != "secret-invalid-history" {
		t.Fatal("config inspection touched history")
	}
}
