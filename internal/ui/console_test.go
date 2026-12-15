package ui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/merefield/clai/internal/model"
)

func TestTerminalTranscriptDistinguishesStepsOutputAndAnswers(t *testing.T) {
	for _, mode := range []string{"colour", "monochrome", "high contrast", "literal", "dumb", "redirected"} {
		t.Run(mode, func(t *testing.T) {
			c, output := markdownConsole(t, 39)
			c.highContrast = mode == "high contrast"
			c.Markdown = mode != "literal"
			switch mode {
			case "monochrome":
				t.Setenv("NO_COLOR", "1")
			case "dumb":
				t.Setenv("TERM", "dumb")
			case "redirected":
				c.width = 0
			}
			c.Notice("Result sharing · api.test", "Commands can contain secrets.")
			c.Action("Agent action 1/10", "Read \"**README**.md\"\x1b[2J")
			c.Command("Agent action 2/10", model.Reply{
				Command: "printf '**literal**'", Info: "Verifies **one** build using the instructions in the guide.",
			})
			_, _ = c.Prompt("execute command? [y/N]: ")
			output.WriteString("y\n")
			if before := c.CommandOutput(); before != nil {
				before()
			}
			output.WriteString("**literal**\n")
			c.OK("[ok]")
			c.Answer("Summary", "The build **passed**.")
			got := output.String()
			plain := ansi.Strip(got)
			if strings.Contains(got, "\x1b[2J") || !strings.Contains(plain, "printf '**literal**'") || !strings.Contains(plain, "**README**.md") {
				t.Fatalf("unsafe or reformatted action: %q", got)
			}
			if (mode == "monochrome" || mode == "dumb" || mode == "redirected") && got != plain {
				t.Fatalf("unexpected styling: %q", got)
			}
			if mode == "dumb" || mode == "redirected" {
				if strings.Contains(plain, "── Output") || strings.Contains(plain, "◆ Summary") || !strings.Contains(plain, "**passed**") {
					t.Fatalf("unexpected layout in plain mode: %q", got)
				}
				return
			}
			rest := plain
			for _, want := range []string{"▸ Agent action 1/10", "▸ Agent action 2/10", "│ Verifies", "› execute command?", "── Output\n**literal**", "[ok]", "◆ Summary"} {
				var ok bool
				if _, rest, ok = strings.Cut(rest, want); !ok {
					t.Fatalf("missing or misplaced %q in %q", want, plain)
				}
			}
			if strings.Contains(got, "**passed**") != (mode == "literal") {
				t.Fatalf("did not respect markdown setting: %q", got)
			}
			if mode == "colour" && (!strings.Contains(got, accent(actionColor).Bold().Styled("▸ Agent action 2/10")) ||
				!strings.Contains(got, accent(noteColor).Bold().Styled("── Output"))) {
				t.Fatalf("lost action or output styling: %q", got)
			}
			for _, line := range strings.Split(plain, "\n") {
				if ansi.StringWidth(line) > c.width-sectionRightMargin {
					t.Fatalf("terminal overflow: %q", line)
				}
			}
		})
	}
}

func TestSpinnerKeepsRedirectedOutputAndDumbTerminalsPlain(t *testing.T) {
	for _, dumb := range []bool{false, true} {
		t.Run(map[bool]string{false: "redirected", true: "dumb"}[dumb], func(t *testing.T) {
			var output bytes.Buffer
			console := New(strings.NewReader(""), &output, &output, true)
			console.interactive = true // stdin is a terminal, stdout may be redirected.
			if dumb {
				t.Setenv("TERM", "dumb")
				console.width = 80
			}
			stop := console.Spinner(context.Background(), "Thinking...")
			stop()
			if got := output.String(); got != "\n  Thinking...\n" {
				t.Fatalf("non-ANSI output contains spinner controls: %q", got)
			}
		})
	}
}

func TestPromptDistinguishesAnAnswerFromEOF(t *testing.T) {
	for _, input := range []string{"answer\n", "answer"} {
		var output bytes.Buffer
		console := New(strings.NewReader(input), &output, &output, true)
		if value, err := console.Prompt("request: "); err != nil || value != "answer" {
			t.Fatalf("final answer lost for %q: %q, %v", input, value, err)
		}
		if value, err := console.Prompt("next: "); !errors.Is(err, io.EOF) || value != "" {
			t.Fatalf("empty EOF hidden: %q, %v", value, err)
		}
	}
}

func TestMultilineExplanationKeepsSectionMargin(t *testing.T) {
	var output bytes.Buffer
	console := New(strings.NewReader(""), &output, &output, true)

	console.Reply(model.Reply{
		Info: "Memory pressure is low.\nCPU load is within available capacity.\nThe machine is not overwhelmed.",
	})

	want := "\n  Memory pressure is low.\n  CPU load is within available capacity.\n  The machine is not overwhelmed.\n"
	if output.String() != want {
		t.Fatalf("output = %q, want %q", output.String(), want)
	}
}

func TestLongExplanationWrapsInsideSectionMargins(t *testing.T) {
	var output bytes.Buffer
	console := New(strings.NewReader(""), &output, &output, true)
	console.width = 36

	console.Reply(model.Reply{
		Info: "Memory pressure is low and CPU load remains comfortably within the machine's available capacity.",
	})

	rendered := strings.TrimSuffix(strings.TrimPrefix(output.String(), "\n"), "\n")
	lines := strings.Split(rendered, "\n")
	if len(lines) < 3 {
		t.Fatalf("explanation did not wrap: %q", output.String())
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, strings.Repeat(" ", sectionLeftMargin)) {
			t.Fatalf("wrapped line lost left margin: %q in %q", line, output.String())
		}
		if width := lipgloss.Width(line); width > console.width-sectionRightMargin {
			t.Fatalf("wrapped line width = %d, want <= %d: %q", width, console.width-sectionRightMargin, line)
		}
	}
}

func TestProviderTextCannotEmitTerminalControlSequences(t *testing.T) {
	var output bytes.Buffer
	console := New(strings.NewReader(""), &output, &output, true)

	console.Reply(model.Reply{
		Command: "printf safe\x1b[2J",
		Info:    "ordinary\x1b]52;c;Y2xpcGJvYXJkBw==\a text\r\x1b[31mred\x1b[0m",
	})

	got := output.String()
	if strings.Contains(got, "\x1b[2J") || strings.Contains(got, "\x1b]") || strings.ContainsAny(got, "\a\r") {
		t.Fatalf("unsafe terminal controls in output: %q", got)
	}
	if !strings.Contains(got, "printf safe") || !strings.Contains(got, "ordinary textred") {
		t.Fatalf("safe text was lost: %q", got)
	}
}

func TestPlainOutputSanitizesWithoutChangingLayout(t *testing.T) {
	var output bytes.Buffer
	console := New(strings.NewReader(""), &output, &output, true)

	console.Plain("[1] user\n  safe\x1b]52;c;Y2xpcGJvYXJk\a\x1b[2J text\n")

	want := "[1] user\n  safe text\n"
	if output.String() != want {
		t.Fatalf("output = %q, want %q", output.String(), want)
	}
}

func TestDangerExplanationWrapsInsideSectionMargins(t *testing.T) {
	var output bytes.Buffer
	console := New(strings.NewReader(""), &output, &output, true)
	console.width = 38

	console.Reply(model.Reply{
		Command: "remove an example",
		Info:    "This permanently removes the selected example and cannot be reversed without a backup.",
		Risk:    model.RiskDanger,
	})

	for _, line := range strings.Split(strings.Trim(output.String(), "\n"), "\n") {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, strings.Repeat(" ", sectionLeftMargin)) {
			t.Fatalf("danger line lost left margin: %q in %q", line, output.String())
		}
		if width := lipgloss.Width(line); width > console.width-sectionRightMargin {
			t.Fatalf("danger line width = %d, want <= %d: %q", width, console.width-sectionRightMargin, line)
		}
	}
}
