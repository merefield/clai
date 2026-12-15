package ui

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// Group is a set of related labels and descriptions in a help or settings view.
type Group struct {
	Title string
	Rows  [][2]string
}

// hanging keeps wrapped lines under the text, including when a prefix is
// coloured or contains a multi-cell character.
func hanging(prefix, text string, width int) string {
	offset := ansi.StringWidth(prefix)
	if width > offset {
		text = ansi.Wrap(text, width-offset, " ")
	}
	lines := strings.Split(text, "\n")
	padding := strings.Repeat(" ", offset)
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
		if i > 0 && lines[i] != "" {
			lines[i] = padding + lines[i]
		}
	}
	return prefix + strings.Join(lines, "\n")
}

func indentLines(text string, columns int) string {
	prefix := strings.Repeat(" ", columns)
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}

// A setting is one literal value. Even a filename can contain a newline.
func singleLine(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, safeTerminalText(text))
}

// Formatted reports whether stdout can show a structured terminal view.
// Input can be redirected independently of the output.
func (c *Console) Formatted() bool { return c.formatWidth() > 0 }

// ListItem prints a local entry with literal, indented details. Keep the
// simple heading and two-space indentation when listing tools in a pipe.
func (c *Console) ListItem(title string, details ...string) {
	width := c.formatWidth()
	var b strings.Builder
	if width > 0 {
		b.WriteString(actionHeading(singleLine(title), width))
	} else {
		b.WriteString(singleLine(title))
	}
	for _, detail := range details {
		b.WriteByte('\n')
		b.WriteString(hanging("  ", singleLine(detail), width))
	}
	if width > 0 {
		c.section(b.String())
	} else {
		c.Plain(b.String() + "\n")
	}
}

// Message keeps a single-line result unadorned for scripts.
func (c *Console) Message(text string) {
	if c.Formatted() {
		c.Info(text)
	} else {
		c.Plain(text + "\n")
	}
}

// Guide aligns values across sections. On narrow terminals the descriptions
// move below their labels. Redirected output stays plain and unwrapped.
func (c *Console) Guide(title, subtitle string, groups ...Group) error {
	width := max(0, c.terminalWidth()-sectionLeftMargin-sectionRightMargin)
	styled := c.Formatted()
	maxLabel := 0
	for _, group := range groups {
		for _, row := range group.Rows {
			maxLabel = max(maxLabel, ansi.StringWidth(singleLine(row[0])))
		}
	}
	var b strings.Builder
	title = singleLine(title)
	if styled {
		title = accent(answerColor).Bold().Styled(hanging("◆ ", title, width))
	}
	b.WriteString(hanging("", title, width))
	if subtitle != "" {
		b.WriteString("\n" + hanging("  ", singleLine(subtitle), width))
	}
	for _, group := range groups {
		heading := singleLine(group.Title)
		if styled {
			heading = actionHeading(heading, width)
		}
		b.WriteString("\n\n" + hanging("", heading, width))
		for _, row := range group.Rows {
			label, value := singleLine(row[0]), singleLine(row[1])
			pad := strings.Repeat(" ", maxLabel-ansi.StringWidth(label)+2)
			if styled {
				label = ansi.Style{}.Bold().Styled(label)
			}
			b.WriteByte('\n')
			available := width - maxLabel - 4
			if width > 0 && available < min(24, ansi.StringWidth(value)) {
				b.WriteString(hanging("  ", label, width) + "\n" + hanging("    ", value, width))
			} else {
				b.WriteString(hanging("  "+label+pad, value, width))
			}
		}
	}
	text := c.display(b.String())
	if width > 0 {
		text = "\n" + indentLines(text, sectionLeftMargin)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err := fmt.Fprintln(c.Out, text)
	return err
}
