package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/merefield/clai/internal/model"
	"github.com/merefield/clai/internal/provider"
	"github.com/merefield/clai/internal/runner"
	"github.com/merefield/clai/internal/systemone"
)

func TestOpenAIDecisionsReviewAgentEditsAndTheExactCheck(t *testing.T) {
	for _, tc := range []struct {
		name, verdict, input string
		passed, prompted     bool
	}{
		{"approved", decisionGreen, "y\n", true, true},
		{"declined", decisionGreen, "n\n", false, true},
		{"refused by auditor", decisionRefusal, "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, out, _ := contextFixture(t)
			a.Client = &fakeClient{responses: []provider.Response{step("pwd", model.RiskNone), summary()}}
			calls := useDecisions(t, a, decisionGreen, decisionGreen, tc.verdict)
			master := useTestTerminal(t, a, out)
			if _, err := master.WriteString("?\ny\ne\nprintf edited\ny\n" + tc.input); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			err := a.Run(ctx, []string{"--agent", "--check", exactCheck, agentGoal})
			want := []string{"printf edited"}
			if tc.passed {
				want = append(want, exactCheck)
			}
			log := out.String()
			notice, consent := strings.Index(log, "OpenAI Decisions receives the check"), strings.Index(log, "allow agent mode")
			if (err == nil) != tc.passed || ctx.Err() != nil || notice < 0 || notice >= consent ||
				!strings.Contains(log, "Results → api.openai.com · Risk review → OpenAI Decisions") || strings.Contains(log, "System One") ||
				!strings.Contains(log, "Your check requires separate approval") || strings.Count(log, "allow agent mode") != 2 ||
				strings.Contains(log, "run verification?") != tc.prompted || !slices.Equal(*calls, []string{"pwd", "printf edited", exactCheck}) ||
				!slices.Equal(a.Runner.(*fakeRunner).calls, want) {
				t.Fatalf("error %v, decisions %v, output %s", err, *calls, log)
			}
		})
	}
}

func TestCheckIsSeparateFromASingleActionTask(t *testing.T) {
	a, out, _ := contextFixture(t)
	a.Config.Set("agent_max_actions", "1")
	a.Config.Set("risk_appetite", "2")
	audit := &fakeSystemOne{risk: systemone.RiskDecision{Risk: "none", Confidence: 1}}
	a.SystemOne = audit
	client := &fakeClient{tools: true, responses: []provider.Response{summary()}}
	a.Client = client
	master := useTestTerminal(t, a, out)
	if _, err := master.WriteString("y\ny\n"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := a.Run(ctx, []string{"agent", "--check=" + exactCheck, agentGoal}); err != nil {
		t.Fatal(err)
	}
	log := out.String()
	notice, consent := strings.Index(log, "System One receives the check"), strings.Index(log, "allow agent mode")
	if notice < 0 || notice >= consent || !strings.Contains(log, "run verification?") ||
		len(client.requests) != 1 || len(audit.riskRequests) != 1 || audit.riskRequests[0].Command != exactCheck ||
		!slices.Equal(a.Runner.(*fakeRunner).calls, []string{exactCheck}) || strings.Contains(a.History.Render(true), "check only") {
		t.Fatalf("wrong verification, consent or history: %s", log)
	}
}

func TestAgentCheckStopsBeforeVerification(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		responses   []provider.Response
		runs        []string
	}{
		{"decline task", "n\n", nil, nil},
		{"decline step", "y\nn\n", []provider.Response{step("pwd", model.RiskNone)}, nil},
		{"incomplete", "y\n", []provider.Response{{FinishReason: "length", Text: summary().Text}}, nil},
		{"action limit", "y\ny\n", []provider.Response{step("pwd", model.RiskNone), summary()}, []string{"pwd"}},
		{"invalid placeholder", "y\n", []provider.Response{step("echo {{VALUE}}", model.RiskNone)}, nil},
		{"stop at handoff", "y\nt\n", []provider.Response{step("pwd", model.RiskNone)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, out, _ := contextFixture(t)
			a.Config.Set("agent_max_actions", "1")
			master := useTestTerminal(t, a, out)
			client := &fakeClient{responses: tc.responses}
			a.Client = client
			if _, err := master.WriteString(tc.input); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			err := a.Run(ctx, []string{"agent", "--check", exactCheck, agentGoal})
			log := out.String()
			if err == nil || errors.Is(err, context.DeadlineExceeded) || len(client.requests) != len(tc.responses) ||
				!slices.Equal(a.Runner.(*fakeRunner).calls, tc.runs) || strings.Contains(log, "run verification?") ||
				strings.Count(log, "Verification · Not run") != 1 || strings.Contains(log, "check only") {
				t.Fatalf("unexpected verification after stop: %v / %s", err, log)
			}
		})
	}
}

func TestInteractiveCheckCannotLeakIntoTheTask(t *testing.T) {
	a, out, _ := contextFixture(t)
	a.Config.Set("agent_appetite", "1")
	master := useTestTerminal(t, a, out)
	if _, err := master.WriteString("/agent --check 'echo private' fix\n/agent fix --check=private\nexit\n"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := a.Run(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if len(a.Client.(*fakeClient).requests) != 0 || len(a.History.Messages) != 0 ||
		strings.Count(out.String(), "Supply --check from your shell") != 2 {
		t.Fatalf("accepted a check inside an interactive request: %s", out)
	}
}

func TestAgentCheckInvalidSyntaxStopsBeforeTask(t *testing.T) {
	a, out, _ := contextFixture(t)
	useTestTerminal(t, a, out)
	a.Runner = runner.Bash{}
	err := a.Run(t.Context(), []string{"--agent", "--check", "if true", agentGoal})
	if err == nil || !strings.Contains(err.Error(), "syntax") || !strings.Contains(out.String(), "Not run") ||
		len(a.History.Messages) != 0 || len(a.Client.(*fakeClient).requests) != 0 {
		t.Fatalf("started a task with an invalid check: %v / %s", err, out)
	}
}

func TestAgentCheckVerdictComesFromBash(t *testing.T) {
	for _, tc := range []struct {
		check, verdict string
		pass           bool
	}{
		{"test -f proof", "Passed (exit 0)", true},
		{"exit 23", "Failed (exit 23)", false},
	} {
		t.Run(tc.verdict, func(t *testing.T) {
			a, out, _ := contextFixture(t)
			master := useTestTerminal(t, a, out)
			a.Config.Set("agent_appetite", "1")
			a.Config.Set("risk_appetite", "2")
			a.Runner = runner.Bash{Stdout: out, Stderr: out}
			client := &fakeClient{responses: []provider.Response{
				step("touch proof && cd ..", model.RiskReversible), summary(),
			}}
			a.Client = client
			if _, err := master.WriteString("y\ny\n"); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			err := a.Run(ctx, []string{"--agent", "--check", tc.check, agentGoal})
			log := out.String()
			if (err == nil) != tc.pass || !strings.Contains(log, tc.verdict) || !strings.Contains(log, "Verified the startup fix.") ||
				strings.Index(log, tc.verdict) < strings.Index(log, "Verified the startup fix.") {
				t.Fatalf("check %q: %v\n%s", tc.check, err, log)
			}
			if len(client.requests) != 2 || !strings.Contains(log, "run verification") || !strings.Contains(log, "danger zone command") {
				t.Fatalf("expected one reviewed check and no follow-up: %s", log)
			}
			for _, req := range client.requests {
				if strings.Contains(requestText(req), tc.check) {
					t.Fatal("check leaked into the task")
				}
			}
		})
	}
}
