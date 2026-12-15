package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/merefield/clai/internal/model"
	"github.com/merefield/clai/internal/runner"
	"github.com/merefield/clai/internal/shellintegration"
	"github.com/merefield/clai/internal/systemone"
)

const exactCheck = "  printf '%s\\n' 'check only' | grep -q 'check only'  "

func TestCheckOptionIsExplicitAndKeepsOneArgument(t *testing.T) {
	for _, args := range [][]string{
		{"--agent", "--check", exactCheck, "--skill", "go", "fix", "parser"},
		{"agent", "--skill", "go", "--check=" + exactCheck, "--", "fix", "parser"},
		{"--check", exactCheck, "--agent", "--skill", "go", "fix", "parser"},
	} {
		task, opts, err := parseRequestOptions(args)
		if err != nil || opts.kind != "agent" || opts.check == nil || opts.check.command != exactCheck ||
			!slices.Equal(opts.skills, []string{"go"}) || strings.Join(task, " ") != "fix parser" {
			t.Fatalf("parse %q: %v, %v, %v", args, task, opts, err)
		}
	}
	for _, args := range [][]string{
		{"--check", "true", "task"}, {"--execute", "--check", "true", "task"},
		{"--question", "--check", "true", "task"}, {"--project", "--check", "true", "task"},
		{"agent", "--check"}, {"agent", "--check", "true"}, {"agent", "--check", "--", "task"},
		{"agent", "--check=", "task"}, {"agent", "--check", "  ", "task"},
		{"agent", "--check", "true", "--check=false", "task"},
		{"--agent", "task", "--check", exactCheck}, {"agent", "task", "--check=" + exactCheck},
		{"agent", "--check", "true", "task", "--check", exactCheck},
	} {
		if _, _, err := parseRequestOptions(args); err == nil || strings.Contains(err.Error(), exactCheck) {
			t.Errorf("accepted or exposed an invalid check in %q: %v", args, err)
		}
	}
	for _, args := range [][]string{
		{"--", "--check", "literal"}, {"--agent", "--", "explain", "--check", "literal"},
		{"--agent", "explain --check literal"}, {"explain", "--check", "literal"},
	} {
		task, opts, err := parseRequestOptions(args)
		if err != nil || opts.check != nil || !strings.Contains(strings.Join(task, " "), "--check") {
			t.Errorf("consumed task text: %q", args)
		}
	}
}

func TestCheckRejectsUnsafeOrInvalidInputWithoutRepair(t *testing.T) {
	a, client, r, _ := agentFixture(t, "")
	r.check = func(command string) (string, error) {
		switch command {
		case "if true":
			return "unexpected EOF", nil
		case "no parser":
			return "", errors.New("parser unavailable")
		default:
			t.Fatalf("invalid command reached the parser: %q", command)
			return "", nil
		}
	}
	for _, command := range []string{"if true", "no parser", "printf \x1b[2J", "echo \xff", "echo {{value}}", "read_file README", "true && clai hello"} {
		if err := a.validateCheck(t.Context(), command); err == nil {
			t.Errorf("accepted %q", command)
		}
	}
	if len(client.requests) != 0 || len(r.calls) != 0 {
		t.Fatal("invalid check was sent for repair or execution")
	}
}

func TestCheckNeedsAForegroundResult(t *testing.T) {
	a, client, r, _ := agentFixture(t, "")
	for _, command := range []string{
		"# only a comment", "  # first\n# second", "false &", "go test ./... & # still running",
		"true; (false &)", "{ false & }", "coproc sleep 1", "true && (false &)", "time { false & }",
	} {
		if err := a.validateCheck(t.Context(), command); err == nil {
			t.Errorf("accepted %q without a completed command", command)
		}
	}
	for _, command := range []string{
		"# a comment\ngo test ./...", "printf '%s' '# &'", "test -f 'A&B' && true",
		"grep 'text' README.md # expected &", "false & wait \"$!\"", "cat <<'END'\n&\nEND",
		"time (true && printf ok)", "true && { false & wait \"$!\"; }",
	} {
		if err := a.validateCheck(t.Context(), command); err != nil {
			t.Errorf("rejected a foreground check %q: %v", command, err)
		}
	}
	if len(client.requests) != 0 || len(r.calls) != 0 {
		t.Fatal("validation ran a command or made a model call")
	}
}

func TestCheckRequiresApprovalAndCannotBeEdited(t *testing.T) {
	for _, tc := range []struct {
		name, input, risk string
		confidence        float64
		second, run       bool
	}{
		{"green declined", "n\n", "none", 1, false, false},
		{"amber approved", "yes\n", "reversible_change", 1, false, true},
		{"danger declined", "y\nn\n", "danger_zone", 1, true, false},
		{"uncertain", "y\nn\n", "none", 0.4, true, false},
		{"danger approved", "y\ny\n", "danger_zone", 1, true, true},
		{"copy", "c\ny\n", "none", 1, false, true},
		{"edit", "e\ntrue\ny\n", "none", 1, false, false},
		{"empty", "\n", "none", 1, false, false},
		{"EOF", "", "none", 1, false, false},
		{"pasted", "yarn test\n", "none", 1, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, client, r, out := agentFixture(t, tc.input, summary())
			a.Config.Set("agent_appetite", "1")
			a.Config.Set("risk_appetite", "2")
			audit := &fakeSystemOne{risk: systemone.RiskDecision{Risk: tc.risk, Confidence: tc.confidence}}
			a.SystemOne = audit
			var copied string
			a.copyClipboard = func(_ context.Context, text string, _ io.Writer) (bool, error) {
				copied = text
				return false, nil
			}
			check := &agentCheck{command: exactCheck}
			a.requestContext.agent.check = check
			err := check.report(a.UI, runTask(t, a))
			if (err == nil) != tc.run || strings.Contains(out.String(), "danger zone command") != tc.second ||
				!strings.Contains(out.String(), "run verification?") || strings.Contains(out.String(), "[y/e/") {
				t.Fatalf("wrong approval: %v / %s", err, out)
			}
			if len(audit.riskRequests) != 1 || audit.riskRequests[0].Command != exactCheck ||
				audit.riskRequests[0].UserRequest != agentGoal || len(client.requests) != 1 {
				t.Fatalf("wrong audit or unexpected model calls: %v", audit.riskRequests)
			}
			if tc.run && !slices.Equal(r.calls, []string{exactCheck}) || !tc.run && len(r.calls) != 0 ||
				(tc.name == "copy" && copied != exactCheck) || strings.Contains(out.String(), "Not run") == tc.run {
				t.Fatalf("unexpected execution: %q / %s", r.calls, out)
			}
		})
	}
}

type unavailableAuditor struct{ fakeSystemOne }

func (*unavailableAuditor) AuditRisk(context.Context, systemone.RiskRequest) (systemone.RiskDecision, error) {
	return systemone.RiskDecision{}, errors.New("audit offline")
}

func TestCheckAuditFailureStopsExecution(t *testing.T) {
	a, _, r, out := agentFixture(t, "y\ny\n", summary())
	a.SystemOne = &unavailableAuditor{}
	check := &agentCheck{command: exactCheck}
	a.requestContext.agent.check = check
	err := check.report(a.UI, runTask(t, a))
	if err == nil || !strings.Contains(err.Error(), "audit offline") || len(r.calls) != 0 || !strings.Contains(out.String(), "Not run") {
		t.Fatalf("audit error did not stop verification: %v / %s", err, out)
	}
}

func TestCheckStopsAfterOneResultAndKeepsOutputPrivate(t *testing.T) {
	for _, tc := range []struct {
		result model.CommandResult
		want   string
	}{
		{model.CommandResult{ExitCode: 0}, "Passed (exit 0)"},
		{model.CommandResult{ExitCode: 7}, "Failed (exit 7)"},
		{model.CommandResult{ExitCode: 130}, "Failed (exit 130)"},
		{model.CommandResult{ExitCode: 130, Interrupted: true}, "Interrupted"},
		{model.CommandResult{ExitCode: -1}, "Interrupted"},
		{model.CommandResult{ExitCode: 1, StartError: errors.New("missing bash")}, "Could not start"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			a, client, r, out := agentFixture(t, "y\n", summary())
			a.Config.Set("confirm_dangerous_commands", "false")
			a.Config.Set("share_command_results", "true")
			tc.result.Command = exactCheck
			tc.result.Stdout = "private verification output"
			tc.result.Stderr = "not a tty"
			r.results = []model.CommandResult{tc.result}
			check := &agentCheck{command: exactCheck}
			a.requestContext.agent.check = check
			err := check.report(a.UI, runTask(t, a))
			if (err == nil) != (tc.result.ExitCode == 0) || !strings.Contains(out.String(), "Verification · "+tc.want) ||
				strings.Count(out.String(), "Verification · ") != 1 || strings.Contains(out.String(), "return to your shell with") {
				t.Fatalf("unexpected status: %v / %s", err, out)
			}
			history := a.History.Render(true)
			if len(r.calls) != 1 || len(client.requests) != 1 || len(a.History.Messages) != 2 ||
				strings.Contains(history, "private verification") || strings.Contains(history, "check only") {
				t.Fatalf("unexpected retry or history: %s", history)
			}
		})
	}
}

func TestCheckOutputErrorIsNotAShellExitCode(t *testing.T) {
	a, _, _, out := agentFixture(t, "")
	f, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	result := (runner.Bash{Stdout: f}).Run(t.Context(), "printf ok; exit 0", runner.RunOptions{Agent: true})
	check := &agentCheck{result: &result}
	if check.report(a.UI, nil) == nil || !strings.Contains(out.String(), "Could not complete") || strings.Contains(out.String(), "(exit ") {
		t.Fatalf("reported an invented exit status for an output failure: %s", out)
	}
}

func TestCheckTerminalHandoffIsNotAPass(t *testing.T) {
	a, _, r, out := agentFixture(t, "n\n", summary())
	check := &agentCheck{command: "tmux attach"}
	a.requestContext.agent.check = check
	err := check.report(a.UI, runTask(t, a))
	if err == nil || len(r.calls) != 0 || !strings.Contains(out.String(), "Not run") || !strings.Contains(out.String(), "return to your shell") {
		t.Fatalf("terminal check executed: %v / %s", err, out)
	}
}

func TestCheckedHandoffPreservesTheCommandAndUnverifiedStatus(t *testing.T) {
	for _, duringCheck := range []bool{false, true} {
		reply := step("pwd", model.RiskReversible)
		if duringCheck {
			reply = summary()
		}
		a, _, r, out := agentFixture(t, "t\n", reply)
		path := filepath.Join(t.TempDir(), "command")
		t.Setenv(shellintegration.HandoffFileEnv, path)
		check := &agentCheck{command: "pwd"}
		a.requestContext.agent.check = check
		err := check.report(a.UI, runTask(t, a))
		data, readErr := os.ReadFile(path)
		if !errors.Is(err, ErrShellHandoff) || !errors.Is(err, ErrVerification) || len(r.calls) != 0 ||
			readErr != nil || !strings.HasSuffix(string(data), "'pwd'") || !strings.Contains(out.String(), "Not run") {
			t.Fatalf("handoff during verification=%t: %v / %q / %s", duringCheck, err, data, out)
		}
	}
}
