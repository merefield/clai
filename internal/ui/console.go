package ui

import (
	"bufio"
	"context"
	"errors"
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
	if width := c.formatWidth(); width > 0 {
		text = hanging("│ ", text, width)
	}
	if !c.highContrast {
		text = accent(noteColor).Italic(true).Styled(text)
	}
	c.section(text)
}

// Notice separates a permission or policy heading from its literal details.
func (c *Console) Notice(title, body string) {
	title, body = safeTerminalText(title), safeTerminalText(body)
	if width := c.formatWidth(); width > 0 {
		title = hanging("▌ ", title, width)
		body = hanging("  ", body, width)
	}
	c.section(accent(noteColor).Bold().Styled(title) + "\n" + body)
}

func (c *Console) Action(label, detail string) {
	label, detail = safeTerminalText(label), safeTerminalText(detail)
	width := c.formatWidth()
	if width > 0 {
		label = actionHeading(label, width)
	}
	if detail != "" {
		if width > 0 && ansi.StringWidth(label)+2+ansi.StringWidth(detail) > width {
			label += "\n" + hanging("  ", detail, width)
		} else {
			label += "  " + detail
		}
	}
	c.section(label)
}

func actionHeading(label string, width int) string {
	return accent(actionColor).Bold().Styled(hanging("▸ ", label, width))
}

func (c *Console) Error(text string) {
	c.status("9", "! ", text)
}

// ReportError formats fatal CLI errors on stderr, including before startup.
func ReportError(out io.Writer, err error) {
	c := New(nil, out, out, false)
	if c.formatWidth() == 0 {
		c.Plain("ERROR: " + err.Error() + "\n")
		return
	}
	c.Error("Error · " + err.Error())
}

func (c *Console) OK(text string) {
	c.status("10", "✓ ", text)
}

func (c *Console) Cancel() {
	if c.formatWidth() == 0 {
		c.section("[cancel]")
		return
	}
	c.status("11", "× ", "Cancelled")
}

func (c *Console) status(color, marker, text string) {
	if text == "" {
		return
	}
	text = safeTerminalText(text)
	if width := c.formatWidth(); width > 0 {
		// Use the terminal foreground for the status itself. Bright green
		// or yellow words can disappear on a light terminal background.
		text = hanging(accent(color).Bold().Styled(marker), text, width)
	}
	c.section(text)
}

// CommandStatus is for ordinary commands and agent steps. Verification has
// its own verdict. Keep the short markers in non-terminal transcripts.
func (c *Console) CommandStatus(failure string) {
	if c.formatWidth() == 0 {
		if failure == "" {
			c.OK("[ok]")
		} else {
			c.Error("[error]")
		}
		return
	}
	if failure == "" {
		c.OK("Done")
	} else {
		c.Error(failure)
	}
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
	if width := c.formatWidth(); width > 0 {
		c.section(accent(answerColor).Bold().Styled(hanging("◆ ", "CLAI v"+safeTerminalText(version), width)))
		if len(tools) > 0 {
			c.Notice("Active tools", strings.Join(tools, ", "))
		}
		return
	}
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
	command := safeTerminalText(reply.Command)
	width := c.formatWidth()
	if width > 0 {
		if label == "" {
			label = "Command"
		}
		// Keep literal spaces in quoted arguments and indent continuations
		// under the command, without padding every line to the longest one.
		lines := strings.Split(ansi.Hardwrap(command, width-3, true), "\n")
		for i, line := range lines {
			lines[i] = " " + commandStyle.Render(" "+line+" ")
		}
		command = actionHeading(safeTerminalText(label), width) + "\n" + strings.Join(lines, "\n")
	} else {
		command = commandStyle.Render(" " + command + " ")
		if label != "" {
			command = safeTerminalText(label) + "\n" + command
		}
	}
	if reply.Risk == model.RiskDanger {
		warning := "DANGER ZONE:"
		if width > 0 {
			warning = hanging(accent("9").Bold().Styled("! "), ansi.Style{}.Bold().Styled(warning), width)
		}
		command += "\n" + warning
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

func (c *Console) promptLabel(label string) string {
	label = safeTerminalText(label)
	width := c.formatWidth()
	if width == 0 {
		if c.terminalWidth() == 0 {
			return "\n  " + label
		}
		return "\n" + hanging("  ", label, c.terminalWidth()-sectionRightMargin) + " "
	}
	if label == "CLAI> " {
		return "\n  " + c.display(accent(actionColor).Bold().Styled("CLAI ›")) + " "
	}
	question := strings.TrimRight(label, " ")
	var hint string
	if i := strings.Index(question, "] (c: "); i >= 0 && strings.HasSuffix(question, "):") {
		question, hint = question[:i+1], question[i+2:]
	}
	body := ansi.Style{}.Bold().Styled(question)
	if hint != "" {
		if ansi.StringWidth(question)+ansi.StringWidth(hint)+3 > width {
			body += "\n"
		} else {
			body += " "
		}
		if !c.highContrast {
			hint = accent(noteColor).Styled(hint)
		}
		body += hint
	}
	marker := accent(actionColor).Bold().Styled("›") + " "
	return "\n" + indentLines(c.display(hanging(marker, body, width)), sectionLeftMargin) + " "
}

// PromptContext lets an interrupt end the CLI while it is waiting for input.
// A canceled console is terminal: the caller must exit without reading again.
func (c *Console) PromptContext(ctx context.Context, label string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	fmt.Fprint(c.Out, c.promptLabel(label))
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

func (c *Console) Secret(ctx context.Context, label string) (string, error) {
	if !c.interactive {
		fmt.Fprint(c.Out, safeTerminalText(label))
		return c.readLine()
	}
	// Hide input before showing the prompt. Restore it here even if an
	// interrupt ends PromptContext while its reader is still blocked.
	restore, err := disableEcho(c.In.(*os.File).Fd())
	if err != nil {
		return "", err
	}
	value, err := c.PromptContext(ctx, label)
	restoreErr := restore()
	fmt.Fprintln(c.Out)
	return value, errors.Join(err, restoreErr)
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
		fmt.Fprint(c.Out, "\n"+hanging("  ", title, c.terminalWidth()-sectionRightMargin))
		return func() { fmt.Fprintln(c.Out) }
	}
	spinnerCtx, cancel := context.WithCancel(ctx)
	// Updating a spinner that wraps onto a second line leaves stale frames.
	title = accent(noteColor).Styled(ansi.Truncate(title, c.formatWidth()-2, "…"))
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

func (c *Console) Setup(ctx context.Context, currentKey, currentAPI, currentModel string, currentRisk int) (key, api, selectedModel string, risk int, err error) {
	const keep = "Press Enter on API key to keep the current value."
	if c.formatWidth() > 0 {
		c.section(accent(answerColor).Bold().Styled("◆ CLAI setup"))
		if currentKey != "" {
			c.Info(keep)
		}
	} else {
		fmt.Fprintln(c.Out, "CLAI setup")
		if currentKey != "" {
			fmt.Fprintln(c.Out, keep)
		}
	}
	key, err = c.Secret(ctx, "API key: ")
	if err != nil {
		return
	}
	if key == "" {
		key = currentKey
	}
	if key == "" {
		err = fmt.Errorf("no API key provided; CLAI is not configured")
		return
	}
	// A saved endpoint can include credentials in userinfo, a query or a
	// fragment. Pressing Enter must retain the full original value.
	if strings.ContainsAny(currentAPI, "@?#") {
		api, err = c.PromptContext(ctx, "API base URL [Enter to keep saved URL]: ")
		if api == "" {
			api = currentAPI
		}
	} else {
		api, err = c.promptDefault(ctx, "API base URL", currentAPI)
	}
	if err != nil {
		return
	}
	selectedModel, err = c.promptDefault(ctx, "Model", currentModel)
	if err != nil {
		return
	}
	riskLabel := "Risk appetite (0=always ask, 1=auto-run green, 2=auto-run green and amber)"
	if c.formatWidth() > 0 {
		c.Notice("Command approvals", "0  Ask before every command\n1  Auto-run green commands\n2  Auto-run green and amber commands")
		riskLabel = "Risk appetite"
	}
	riskText, promptErr := c.promptDefault(ctx, riskLabel, strconv.Itoa(currentRisk))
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

func (c *Console) promptDefault(ctx context.Context, label, current string) (string, error) {
	prompt := fmt.Sprintf("%s [%s]: ", label, current)
	if width := c.formatWidth(); width > 0 && ansi.StringWidth(prompt)+2 > width {
		c.Notice("Current "+label, current)
		prompt = label + " [Enter to keep]: "
	}
	value, err := c.PromptContext(ctx, prompt)
	if value == "" {
		value = current
	}
	return value, err
}

func (c *Console) section(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	text = c.display(text)
	width := c.terminalWidth() - sectionLeftMargin - sectionRightMargin
	if width > 0 && lipgloss.Width(text) > width {
		text = ansi.Wrap(text, width, " ")
	}
	if c.formatWidth() > 0 {
		fmt.Fprintf(c.Out, "\n%s\n", indentLines(text, sectionLeftMargin))
		return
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
