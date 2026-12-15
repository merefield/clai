package ui

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"

	"github.com/merefield/clai/internal/model"
)

type Console struct {
	In           io.Reader
	Out          io.Writer
	Err          io.Writer
	reader       *bufio.Reader
	interactive  bool
	highContrast bool
	// Markdown is enabled for response prose when stdout has a terminal width.
	Markdown bool
	width    int
	mu       sync.Mutex
}

const (
	sectionLeftMargin  = 2
	sectionRightMargin = 2
	// Use the terminal's own palette. Green, yellow and red stay reserved
	// for command risk and status.
	actionColor = "14" // bright cyan
	noteColor   = "12" // bright blue
	answerColor = "13" // bright magenta
)

func New(in io.Reader, out, errOut io.Writer, highContrast bool) *Console {
	interactive := false
	if f, ok := in.(*os.File); ok {
		interactive = term.IsTerminal(int(f.Fd()))
	}
	return &Console{In: in, Out: out, Err: errOut, reader: bufio.NewReader(promptReader{in}), interactive: interactive, highContrast: highContrast, Markdown: true}
}

// Child commands inherit the same input file. Do not buffer past a prompt's
// newline, including when confirmations and command input arrive together.
type promptReader struct{ io.Reader }

func (r promptReader) Read(p []byte) (int, error) {
	if len(p) > 1 {
		p = p[:1]
	}
	return r.Reader.Read(p)
}

func (c *Console) Interactive() bool { return c.interactive }

func accent(color string) ansi.Style {
	return ansi.Style{}.ForegroundColor(lipgloss.Color(color))
}

// Keep labels in monochrome terminals. Avoid adding layout or escape
// sequences to redirected output, dumb terminals and very narrow displays.
func (c *Console) formatWidth() int {
	width := c.terminalWidth() - sectionLeftMargin - sectionRightMargin
	if width < 12 || os.Getenv("TERM") == "dumb" {
		return 0
	}
	return width
}

func (c *Console) display(text string) string {
	if c.formatWidth() == 0 || os.Getenv("NO_COLOR") != "" {
		return ansi.Strip(text)
	}
	return text
}

func (c *Console) Info(text string) {
	if text == "" {
		return
	}
	text = safeTerminalText(text)
	if !c.highContrast {
		text = accent(noteColor).Italic(true).Styled(text)
	}
	c.section(text)
}

// Notice separates a permission or policy heading from its literal details.
func (c *Console) Notice(title, body string) {
	c.section(accent(noteColor).Bold().Styled(safeTerminalText(title)) + "\n" + safeTerminalText(body))
}

func (c *Console) Action(label, detail string) {
	label, detail = safeTerminalText(label), safeTerminalText(detail)
	width := c.formatWidth()
	if width > 0 {
		label = actionHeading(label, width)
	}
	if detail != "" {
		if width > 0 && ansi.StringWidth(label)+2+ansi.StringWidth(detail) > width {
			label += "\n"
		}
		label += "  " + detail
	}
	c.section(label)
}

func actionHeading(label string, width int) string {
	return accent(actionColor).Bold().Styled(hanging("▸ ", label, width))
}

func (c *Console) Error(text string) {
	if text == "" {
		return
	}
	c.section(lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render(safeTerminalText(text)))
}

func (c *Console) OK(text string) {
	c.section(lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Render(safeTerminalText(text)))
}

func (c *Console) Cancel() {
	c.section(lipgloss.NewStyle().Foreground(lipgloss.Color("11")).Render("[cancel]"))
}

// CommandOutput keeps the plain separator in logs. On a terminal, wait for
// actual output so a silent command never leaves an empty heading.
func (c *Console) CommandOutput() func() {
	if c.formatWidth() == 0 {
		c.BlankLine()
		return nil
	}
	return func() {
		c.section(accent(noteColor).Bold().Styled("── Output"))
	}
}

func (c *Console) BlankLine() {
	c.mu.Lock()
	defer c.mu.Unlock()
	fmt.Fprintln(c.Out)
}

// Plain writes untrusted text without styling while still removing terminal
// control sequences. It is used for preformatted output such as history.
func (c *Console) Plain(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fmt.Fprint(c.Out, safeTerminalText(text))
}

func (c *Console) Title(version string, tools []string) {
	style := lipgloss.NewStyle().Bold(true)
	c.section("🤖 " + style.Render("CLAI v"+safeTerminalText(version)))
	if len(tools) > 0 {
		fmt.Fprintln(c.Out, "\n🔧 "+c.display(style.Render("Activated Tools")))
		for _, name := range tools {
			fmt.Fprintf(c.Out, "  %s\n", c.display(style.Render(safeTerminalText(name))))
		}
	}
}

func (c *Console) Reply(reply model.Reply) {
	if reply.Command == "" {
		c.Answer("Answer", reply.Info)
		return
	}
	c.Command("", reply)
}

func (c *Console) Command(label string, reply model.Reply) {
	color := "10"
	if reply.Risk == model.RiskReversible {
		color = "11"
	}
	if reply.Risk == model.RiskDanger {
		color = "9"
	}
	commandStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Background(lipgloss.Color("236"))
	command := commandStyle.Render(" " + safeTerminalText(reply.Command) + " ")
	width := c.formatWidth()
	if width > 0 {
		if label == "" {
			label = "Command"
		}
		command = actionHeading(safeTerminalText(label), width) + "\n" + command
	} else if label != "" {
		command = safeTerminalText(label) + "\n" + command
	}
	if reply.Risk == model.RiskDanger {
		command += "\n" + accent("9").Bold().Styled("DANGER ZONE:")
	}
	if reply.Info != "" {
		if width > 0 {
			command += "\n" + c.explanation(reply.Info, width)
		} else {
			command += "\n\n" + safeTerminalText(reply.Info)
		}
	}
	c.section(command)
}

func (c *Console) Prompt(label string) (string, error) {
	return c.PromptContext(context.Background(), label)
}

// PromptContext lets an interrupt end the CLI while it is waiting for input.
// A canceled console is terminal: the caller must exit without reading again.
func (c *Console) PromptContext(ctx context.Context, label string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	label = safeTerminalText(label)
	if width := c.formatWidth(); width > 0 {
		label = accent(actionColor).Bold().Styled("›") + " " + ansi.Style{}.Bold().Styled(strings.TrimSuffix(label, " ")) + " "
		label = ansi.Wrap(label, width, " ")
		label = strings.ReplaceAll(label, "\n", "\n  ")
	}
	fmt.Fprintf(c.Out, "\n  %s", c.display(label))
	if !c.interactive || ctx.Done() == nil {
		return c.readLine()
	}
	type input struct {
		line string
		err  error
	}
	done := make(chan input, 1)
	go func() {
		line, err := c.readLine()
		done <- input{line, err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case answer := <-done:
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return answer.line, answer.err
	}
}

func (c *Console) readLine() (string, error) {
	line, err := c.reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	// A final unterminated answer is still usable, but an empty EOF must
	// reach callers so they can leave a prompt/session instead of looping.
	if err == io.EOF && line != "" {
		err = nil
	}
	return strings.TrimSpace(line), err
}

func (c *Console) Secret(label string) (string, error) {
	fmt.Fprint(c.Out, safeTerminalText(label))
	if f, ok := c.In.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		value, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(c.Out)
		return strings.TrimSpace(string(value)), err
	}
	value, err := c.reader.ReadString('\n')
	return strings.TrimSpace(value), err
}

func (c *Console) Choice(label string) (string, error) {
	return c.ChoiceContext(context.Background(), label)
}

func (c *Console) ChoiceContext(ctx context.Context, label string) (string, error) {
	value, err := c.PromptContext(ctx, label)
	value = strings.ToLower(value)
	// Accept the displayed key or its full word. A pasted command such as
	// "yarn test" must not count as approval just because it starts with y.
	switch value {
	case "yes", "no", "edit", "copy", "terminal":
		value = value[:1]
	}
	return value, err
}

func (c *Console) Spinner(ctx context.Context, title string) func() {
	title = safeTerminalText(title)
	if !c.interactive || c.formatWidth() == 0 || os.Getenv("NO_COLOR") != "" {
		fmt.Fprintf(c.Out, "\n  %s", title)
		return func() { fmt.Fprintln(c.Out) }
	}
	spinnerCtx, cancel := context.WithCancel(ctx)
	title = accent(noteColor).Styled(title)
	done := make(chan struct{})
	go func() {
		defer close(done)
		frames := []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		index := 0
		for {
			select {
			case <-spinnerCtx.Done():
				c.mu.Lock()
				fmt.Fprint(c.Out, "\r\033[2K")
				c.mu.Unlock()
				return
			case <-ticker.C:
				c.mu.Lock()
				fmt.Fprintf(c.Out, "\r  %c %s", frames[index%len(frames)], title)
				c.mu.Unlock()
				index++
			}
		}
	}()
	return func() { cancel(); <-done }
}

// safeTerminalText removes terminal control sequences from provider- and
// plugin-controlled text before CLAI adds its own styling. Newlines are kept
// for readable multi-line responses and tabs become ordinary spaces.
func safeTerminalText(text string) string {
	text = ansi.Strip(text)
	return strings.Map(func(r rune) rune {
		switch r {
		case '\n':
			return r
		case '\t':
			return ' '
		}
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return -1
		}
		return r
	}, text)
}

func (c *Console) Setup(currentKey, currentAPI, currentModel string, currentRisk int) (key, api, selectedModel string, risk int, err error) {
	fmt.Fprintln(c.Out, "CLAI setup")
	if currentKey != "" {
		fmt.Fprintln(c.Out, "Press Enter on API key to keep the current value.")
	}
	key, err = c.Secret("API key: ")
	if err != nil && err != io.EOF {
		return
	}
	if key == "" {
		key = currentKey
	}
	if key == "" {
		err = fmt.Errorf("no API key provided; CLAI is not configured")
		return
	}
	api, err = c.promptDefault("API base URL", currentAPI)
	if err != nil {
		return
	}
	selectedModel, err = c.promptDefault("Model", currentModel)
	if err != nil {
		return
	}
	riskText, promptErr := c.promptDefault("Risk appetite (0=always prompt, 1=auto-run green, 2=auto-run amber)", strconv.Itoa(currentRisk))
	if promptErr != nil {
		err = promptErr
		return
	}
	risk, err = strconv.Atoi(riskText)
	if err != nil || risk < 0 || risk > 2 {
		risk = 0
		err = nil
	}
	return
}

func (c *Console) promptDefault(label, current string) (string, error) {
	value, err := c.Prompt(fmt.Sprintf("%s [%s]: ", label, current))
	if value == "" {
		value = current
	}
	return value, err
}

func (c *Console) section(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	text = c.display(text)
	if width := c.terminalWidth(); width > sectionLeftMargin+sectionRightMargin {
		text = ansi.Wrap(text, width-sectionLeftMargin-sectionRightMargin, " ")
	}
	margin := strings.Repeat(" ", sectionLeftMargin)
	fmt.Fprintf(c.Out, "\n%s%s\n", margin, strings.ReplaceAll(text, "\n", "\n"+margin))
}

func (c *Console) terminalWidth() int {
	if c.width > 0 {
		return c.width
	}
	file, ok := c.Out.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return 0
	}
	width, _, err := term.GetSize(int(file.Fd()))
	if err != nil {
		return 0
	}
	return width
}
