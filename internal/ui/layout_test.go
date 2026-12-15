package ui

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/clai/internal/model"
)

func TestSetupKeepsMaskedCredentialsAndRiskChoice(t *testing.T) {
	for _, width := range []int{0, 42, 80} {
		var out bytes.Buffer
		c := New(strings.NewReader("\n\n\n\n"), &out, &out, true)
		c.width = width
		const url = "https://user:private-password@example.test/v1?token=private-token"
		key, api, model, risk, err := c.Setup(t.Context(), "private-key", url, "local", 2)
		if err != nil || key != "private-key" || api != url || model != "local" || risk != 2 ||
			strings.Contains(out.String(), "private") || !strings.Contains(out.String(), "Risk appetite") {
			t.Fatalf("setup disclosed or changed a setting at width %d: %v", width, err)
		}
	}
}

func TestStatusMessagesAndDiagnosticControls(t *testing.T) {
	c, out := markdownConsole(t, 80)
	c.CommandStatus("")
	c.CommandStatus("Failed (exit 7)")
	c.Cancel()
	plain := ansi.Strip(out.String())
	for _, want := range []string{"  ✓ Done", "  ! Failed (exit 7)", "  × Cancelled"} {
		if !strings.Contains(plain, want) {
			t.Errorf("missing %q in %q", want, plain)
		}
	}
	out.Reset()
	c.width = 0
	c.CommandStatus("")
	c.CommandStatus("Failed (exit 7)")
	c.Cancel()
	ReportError(out, errors.New("failed\x1b[2J\x1b]52;c;dGVzdA==\a safely"))
	if got := out.String(); got != "\n  [ok]\n\n  [error]\n\n  [cancel]\nERROR: failed safely\n" {
		t.Fatalf("unexpected plain output: %q", got)
	}
}

func checkLayout(t *testing.T, text string, width int) {
	t.Helper()
	for _, line := range strings.Split(ansi.Strip(text), "\n") {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "  ") || ansi.StringWidth(line) > width-sectionRightMargin {
			t.Fatalf("line outside margins at %d columns: %q", width, line)
		}
	}
}

func TestGuideAlignsLabelsAndStacksLongValues(t *testing.T) {
	for _, width := range []int{12, 24, 39, 51, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			c, out := markdownConsole(t, width)
			err := c.Guide("Settings", "/tmp/a\nfile\x1b[2J",
				Group{Title: "Provider", Rows: [][2]string{{"模型", "gpt-6"}, {"API key", "Set"}}},
				Group{Title: "Access", Rows: [][2]string{{"Directory sharing", "Off"}, {"Project files", "Ask first or use --project"}}})
			if err != nil {
				t.Fatal(err)
			}
			checkLayout(t, out.String(), width)
			plain := ansi.Strip(out.String())
			if strings.Contains(out.String(), "\x1b[2J") || strings.Contains(plain, "a\nfile") {
				t.Fatalf("untrusted data changed layout: %q", out.String())
			}
			if width >= 39 {
				for _, value := range []string{"gpt-6", "Set", "Off"} {
					found := false
					for line := range strings.SplitSeq(plain, "\n") {
						if head, ok := strings.CutSuffix(line, value); ok && ansi.StringWidth(head) == 23 {
							found = true
							break
						}
					}
					if !found {
						t.Fatalf("missing or unaligned value %q in %q", value, plain)
					}
				}
			}
			if width == 39 && !strings.Contains(plain, "    Project files\n      Ask first or use --project") {
				t.Fatalf("long value should have its own line: %q", plain)
			}
		})
	}
}

func TestLocalListingsKeepLiteralTextAndPlainTranscripts(t *testing.T) {
	c, out := markdownConsole(t, 32)
	t.Setenv("NO_COLOR", "1")
	c.ListItem("build · project", "/some/long/path/to/a/skill/SKILL.md", "Read **this** file\ncarefully.\x1b[2J")
	c.Message("Reloaded 1 skill.")
	checkLayout(t, out.String(), 32)
	for _, want := range []string{"  ▸ build · project", "    /some/long/path", "    Read **this** file", "    carefully.", "  │ Reloaded 1 skill."} {
		if !strings.Contains(out.String(), want) || strings.Contains(out.String(), "\x1b") {
			t.Fatalf("expected literal %q in %q", want, out.String())
		}
	}
	out.Reset()
	c.width = 0
	c.ListItem("demo (demo.json)", "lookup", "validate")
	c.Message("Reloaded 2 external tools.")
	if want := "demo (demo.json)\n  lookup\n  validate\nReloaded 2 external tools.\n"; out.String() != want {
		t.Fatalf("changed listing in pipe: %q", out.String())
	}
}

func TestTerminalAlignmentAndLiteralCommands(t *testing.T) {
	for _, width := range []int{18, 32, 39, 56, 84, 140} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			c, out := markdownConsole(t, width)
			t.Setenv("NO_COLOR", "1")
			c.Notice("Agent mode · confirm every command", "Commands run as you and may change files outside this project.")
			c.Action("Agent action 1/10", "Read a long path with spaces and 界 in the filename")
			c.Info("This message should wrap cleanly under the leading marker.")
			_, _ = c.Prompt("execute command? [y/e/c/t/N] (c: copy, t: return to shell): ")
			c.CommandStatus("Failed (exit 17)")
			c.Answer("Summary", "**Read** the file. Review the diagnostics before trying again.")
			if strings.Contains(out.String(), "\x1b") {
				t.Fatalf("escaped output under NO_COLOR: %q", out.String())
			}
			checkLayout(t, out.String(), width)
			out.Reset()
			const command = "printf '%s' 'one    two 界 **three** and   four'"
			c.Command("Command", model.Reply{Command: command, Risk: model.RiskNone})
			checkLayout(t, out.String(), width)
			lines := strings.Split(strings.Trim(out.String(), "\n"), "\n")
			var restored strings.Builder
			for _, line := range lines[1:] {
				if !strings.HasPrefix(line, "    ") {
					t.Fatalf("command did not align under its label: %q", line)
				}
				restored.WriteString(strings.TrimSuffix(line[4:], " "))
			}
			if restored.String() != command {
				t.Fatalf("command contents changed: %q", restored.String())
			}
		})
	}
}

func TestMarkdownListWrappingKeepsCodeLiteral(t *testing.T) {
	c, out := markdownConsole(t, 39)
	c.Answer("Answer", "## Start here\n\n1. Install the dependencies.\n2. Run `make build` from the project root.\n\n```text\n1. example\nsecond line\n```")
	plain := ansi.Strip(out.String())
	if !strings.Contains(plain, "2. Run make build from the\n     project root.") ||
		!strings.Contains(plain, "    1. example\n    second line") {
		t.Fatalf("list or fenced block was misaligned: %q", plain)
	}
	checkLayout(t, plain, 39)
}
