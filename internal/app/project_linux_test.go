package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/merefield/clai/internal/model"
	"github.com/merefield/clai/internal/projectfiles"
	"github.com/merefield/clai/internal/provider"
	"github.com/merefield/clai/internal/systemone"
	"github.com/merefield/clai/internal/ui"
)

func useTestTerminal(t *testing.T, a *Application, out io.Writer) *os.File {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	master := os.NewFile(uintptr(fd), "project-pty")
	t.Cleanup(func() { master.Close() })
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	number, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { slave.Close() })
	a.UI = ui.New(slave, out, out, true)
	return master
}

func TestIncompleteFirstReadCannotRequestProjectAccess(t *testing.T) {
	a, out, root := contextFixture(t)
	contextFile(t, filepath.Join(root, "README.md"), "project evidence")
	master := useTestTerminal(t, a, out)
	if _, err := master.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	client := &fakeClient{tools: true, responses: []provider.Response{
		{FinishReason: "incomplete", ToolCalls: []model.ToolCall{projectCall(projectfiles.Read, `{"path":"README.md"}`)}},
		summary(),
	}}
	a.Client = client
	if err := a.Run(t.Context(), []string{projectQuestion}); err == nil || len(client.requests) != 1 || strings.Contains(out.String(), "allow read-only") {
		t.Fatalf("partial reply initiated a read: %v / %d / %s", err, len(client.requests), out)
	}
}

func TestProjectToolSyntaxCannotBecomeAShellProposal(t *testing.T) {
	read := step(`read_file("README.md")`, model.RiskNone)
	for _, replies := range [][]provider.Response{{read}, {step("if true", model.RiskNone), read}} {
		a, out, _ := contextFixture(t)
		useTestTerminal(t, a, out)
		a.Config.Set("risk_appetite", "2")
		client := &fakeClient{tools: true, responses: replies}
		a.Client = client
		r := a.Runner.(*fakeRunner)
		r.check = func(command string) (string, error) {
			if command != "if true" {
				t.Fatalf("unexpected command reached the Bash parser: %s", command)
			}
			return "unexpected EOF", nil
		}
		err := a.Run(t.Context(), []string{projectQuestion})
		if !errors.Is(err, errProjectToolCommand) || len(client.requests) != len(replies) || len(r.calls) != 0 {
			t.Fatalf("invalid file request: %v, calls=%v, output=%s", err, r.calls, out)
		}
		if len(replies) == 2 && strings.Contains(client.requests[1].Messages[0].ContentText(), "call read_file") {
			t.Fatal("shell repair advertised unavailable file tools")
		}
	}
}

// A terminal matters here. A pipe containing "y" must never opt users in.
func TestTerminalProjectQuestion(t *testing.T) {
	for _, mode := range []string{"auto", "routed", "question", "decline"} {
		t.Run(mode, func(t *testing.T) {
			a, out, root := contextFixture(t)
			contextFile(t, filepath.Join(root, "README.md"), "Run make serve to start the app.")
			master := useTestTerminal(t, a, out)
			a.Config.Set("risk_appetite", "2")
			a.Config.Set("use_tools", "true")
			a.Tools = testTools(t, fakeTool{})
			args := strings.Fields(projectQuestion)
			answer := "y\nn\n"
			switch mode {
			case "routed":
				a.SystemOne = &fakeSystemOne{intent: systemone.IntentDecision{Intent: systemone.IntentQuestion, Confidence: 1}}
			case "question":
				args = append([]string{"--question"}, args...)
			case "decline":
				answer = "n\n"
			}
			if _, err := master.WriteString(answer); err != nil {
				t.Fatal(err)
			}
			client := &fakeClient{tools: true, responses: []provider.Response{
				{ToolCalls: []model.ToolCall{projectCall(projectfiles.Read, `{"path":"README.md"}`)}},
				{Text: `{"cmd":"make serve","info":"See the README for startup instructions.","risk":"none","variables":[]}`},
			}}
			a.Client = client
			if err := a.Run(t.Context(), args); err != nil {
				t.Fatal(err)
			}
			if len(client.requests[0].Tools) != 4 || strings.Count(out.String(), "allow read-only project access?") != 1 || len(a.Runner.(*fakeRunner).calls) > 0 {
				t.Fatalf("unexpected tools, prompt or execution: %v / %s", client.requests[0].Tools, out)
			}
			if mode == "decline" {
				if len(client.requests) != 1 || !strings.Contains(out.String(), "[cancel]") {
					t.Fatalf("continued after decline: %s", out)
				}
				return
			}
			if len(client.requests) != 2 || len(client.requests[1].Tools) != 3 || !strings.Contains(requestText(client.requests[1]), "Run make serve to start") || !strings.Contains(out.String(), "See the README") {
				t.Fatalf("project read did not produce a read-only continuation: %s", out)
			}
		})
	}
}
