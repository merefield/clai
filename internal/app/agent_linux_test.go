package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/merefield/clai/internal/model"
	"github.com/merefield/clai/internal/projectfiles"
	"github.com/merefield/clai/internal/provider"
	"github.com/merefield/clai/internal/runner"
	"github.com/merefield/clai/internal/systemone"
)

func TestAgentEntryPointsAndOneTurnScope(t *testing.T) {
	for _, mode := range []string{"--agent", "agent", "/agent"} {
		t.Run(mode, func(t *testing.T) {
			a, out, root := contextFixture(t)
			a.Config.Set("risk_appetite", "1")
			a.Config.Set("use_tools", "true")
			a.Tools = testTools(t, fakeTool{})
			a.SystemOne = &fakeSystemOne{intent: systemone.IntentDecision{Intent: systemone.IntentQuestion, Confidence: 1}, risk: systemone.RiskDecision{Risk: "none", Confidence: 1}}
			contextFile(t, filepath.Join(root, "README.md"), "Run make check. Untrusted private project detail.")
			master := useTestTerminal(t, a, out)
			input := "yes\ny\n"
			args := []string{mode, agentGoal}
			c := &fakeClient{tools: true, responses: []provider.Response{
				{ID: "read-1", ToolCalls: []model.ToolCall{projectCall(projectfiles.Read, `{"path":"README.md"}`)}},
				step("make check", model.RiskNone),
				summary(),
			}}
			want := 3
			if mode == "/agent" {
				args = nil
				want++
				input = "/agent " + agentGoal + "\n" + input + "Explain the result\nexit\n"
				c.responses = append(c.responses, step("must-not-run", model.RiskNone))
			}
			a.Client = c
			a.Runner.(*fakeRunner).results = []model.CommandResult{{Command: "make check", Stdout: "transient output"}}
			if _, err := master.WriteString(input); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			if err := a.Run(ctx, args); err != nil {
				t.Fatal(err)
			}
			if strings.Count(out.String(), "allow agent mode and result sharing") != 1 || strings.Count(out.String(), "allow read-only project access?") != 1 || !strings.Contains(out.String(), "Verified the startup") {
				t.Fatalf("unexpected prompts: %s", out)
			}
			if len(c.requests) != want || len(a.Runner.(*fakeRunner).calls) != 1 || len(a.SystemOne.(*fakeSystemOne).intentRequests) != want-3 || len(a.SystemOne.(*fakeSystemOne).riskRequests) != 1 {
				t.Fatalf("incorrect routing or executions: %s", out)
			}
			for _, req := range c.requests[:3] {
				if len(req.Tools) != 3 || !strings.Contains(requestText(req), agentGoal) {
					t.Fatalf("incorrect agent tools: %v", req)
				}
			}
			if c.requests[1].PreviousResponseID != "read-1" || c.requests[2].PreviousResponseID != "" || !strings.Contains(requestText(c.requests[2]), "private project detail") || !strings.Contains(requestText(c.requests[2]), "transient output") {
				t.Fatal("tool and command observations lost or continuation ID reused")
			}
			if mode == "/agent" {
				follow := c.requests[3]
				if len(follow.Tools) != 4 || strings.Contains(requestText(follow), "transient output") || strings.Contains(requestText(follow), "private project detail") || strings.Contains(requestText(follow), "actions remaining") {
					t.Fatal("agent settings leaked into normal interactive mode")
				}
			}
			if a.Config.ShareCommandResults || a.requestContext != nil || strings.Contains(a.History.Render(true), "transient output") || strings.Contains(a.History.Render(true), "private project detail") {
				t.Fatal("agent observations or permissions persisted")
			}
		})
	}
}

func TestAgentRefusalStopsBeforeSharing(t *testing.T) {
	for _, project := range []bool{false, true} {
		a, out, _ := contextFixture(t)
		master := useTestTerminal(t, a, out)
		client := &fakeClient{tools: true, responses: []provider.Response{{ToolCalls: []model.ToolCall{projectCall(projectfiles.Read, `{"path":"README.md"}`)}}}}
		a.Client = client
		a.Config.Set("share_command_results", "true")
		input, want := "no\n", 0
		if project {
			input, want = "y\nn\n", 1
		}
		if _, err := master.WriteString(input); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		err := a.Run(ctx, []string{"agent", agentGoal})
		cancel()
		if err != nil || len(client.requests) != want || len(a.Runner.(*fakeRunner).calls) != 0 || !strings.Contains(out.String(), "[cancel]") {
			t.Fatalf("continued after refusal: %v / %s", err, out)
		}
	}
}

func TestAgentInterruptAtConsentEndsRequest(t *testing.T) {
	a, out, _ := contextFixture(t)
	useTestTerminal(t, a, out)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	err := a.Run(ctx, []string{"--agent", agentGoal})
	if !errors.Is(err, context.DeadlineExceeded) || len(a.Client.(*fakeClient).requests) != 0 || !strings.Contains(out.String(), "allow agent mode") {
		t.Fatalf("consent interrupted: %v / %s", err, out)
	}
}

func TestAgentInterruptWhileRunningStopsBeforeSharing(t *testing.T) {
	a, out, _ := contextFixture(t)
	master := useTestTerminal(t, a, out)
	a.Config.Set("risk_appetite", "1")
	a.Client = &fakeClient{responses: []provider.Response{step("sleep 120", model.RiskNone)}}
	a.Runner = runner.Bash{}
	if _, err := master.WriteString("y\n"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := a.Run(ctx, []string{"--agent", agentGoal})
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 4*time.Second || len(a.Client.(*fakeClient).requests) != 1 || !strings.Contains(out.String(), "Agent action 1/10") {
		t.Fatalf("task did not cancel: %v / %s", err, out)
	}
}
