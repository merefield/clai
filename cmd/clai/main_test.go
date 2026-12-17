package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/merefield/clai/internal/app"
	"github.com/merefield/clai/internal/runner"
)

func TestRootCommandHistoryNeedsNoExecutionMarker(t *testing.T) {
	if runner.InsideCLAI() {
		t.Skip("this test invokes the CLI and requires a non-CLAI parent")
	}
	root := t.TempDir()
	t.Setenv("CLAI_CONFIG", filepath.Join(root, "clai.cfg"))
	t.Setenv("CLAI_HISTORY", filepath.Join(root, "history.json"))
	// A second attempt to register this process would fail.
	release, err := runner.RegisterExecution()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	command := newRootCommand(t.Context())
	command.SetArgs([]string{"--show-history"})
	if err := command.Execute(); err != nil {
		t.Fatalf("history required an execution marker: %v", err)
	}
}

func TestUpdateDoesNotHijackRequests(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{[]string{"update"}, true},
		{[]string{"update", "--check"}, true},
		{[]string{"update", "--force"}, true},
		{[]string{"update", "my", "packages"}, false},
		{[]string{"update my packages"}, false},
		{[]string{"--question", "update"}, false},
		{nil, false},
	} {
		if isUpdateCommand(tc.args) != tc.want {
			t.Errorf("misrouted %q", tc.args)
		}
	}
}

func TestUpdateBeforeProviderSetup(t *testing.T) {
	t.Setenv("CLAI_CONFIG", t.TempDir())
	for _, flag := range []string{"--help", "--force"} {
		var out bytes.Buffer
		command := newRootCommand(t.Context())
		command.SetOut(&out)
		command.SetErr(&out)
		command.SetArgs([]string{"update", flag})
		err := command.Execute()
		if err != nil {
			out.WriteString(err.Error())
		}
		if (err == nil) != (flag == "--help") || !strings.Contains(out.String(), "Usage: clai update") {
			t.Fatalf("update %s: %v: %s", flag, err, out.String())
		}
	}
}

func TestRootCommandVersion(t *testing.T) {
	command := newRootCommand(context.Background())
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetArgs([]string{"--version"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if got, want := output.String(), "clai version "+app.CurrentVersion()+"\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestRootCommandShellInit(t *testing.T) {
	command := newRootCommand(context.Background())
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetArgs([]string{"shell-init", "bash"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "alias clai=") || !strings.Contains(output.String(), "set -f") {
		t.Fatalf("output = %q", output.String())
	}
}

func TestRootCommandRejectsInvalidShellInit(t *testing.T) {
	command := newRootCommand(context.Background())
	command.SetArgs([]string{"shell-init"})
	if err := command.Execute(); err == nil || !strings.Contains(err.Error(), "usage: clai shell-init") {
		t.Fatalf("error = %v", err)
	}
}
