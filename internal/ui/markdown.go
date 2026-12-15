package ui

import (
	"os"
	"regexp"
	"strings"

	"charm.land/glamour/v2"
	glamouransi "charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"github.com/charmbracelet/x/ansi"
)

// Answer separates the model's conclusions from commands and their output.
func (c *Console) Answer(title, text string) {
	if text == "" {
		return
	}
	width := c.formatWidth()
	if width == 0 {
		c.section(safeTerminalText(text))
		return
	}
	prose := c.prose(text, width-2)
	// A direct answer may already have a Markdown title. Keep the explicit
	// labels on summaries and interpretations that follow command output.
	if title == "Answer" && c.Markdown && strings.HasPrefix(strings.TrimSpace(text), "#") &&
		!strings.HasPrefix(strings.TrimSpace(ansi.Strip(prose)), "#") {
		c.section(prose)
		return
	}
	heading := accent(answerColor).Bold().Styled(hanging("◆ ", safeTerminalText(title), width))
	c.section(heading + "\n" + indentLines(ansi.Wrap(prose, width-2, " "), 2))
}

func (c *Console) explanation(text string, width int) string {
	const marker = "│ "
	width -= ansi.StringWidth(marker)
	prose := ansi.Wrap(c.prose(text, width), width, " ")
	prose = marker + strings.ReplaceAll(prose, "\n", "\n"+marker)
	if !c.highContrast {
		// Restore the commentary colour after each styled Markdown span.
		note := accent(noteColor)
		prose = note.Styled(strings.ReplaceAll(prose, ansi.ResetStyle, ansi.ResetStyle+note.String()))
	}
	return prose
}

func (c *Console) prose(text string, width int) string {
	prose := safeTerminalText(text)
	if !c.Markdown || width < 12 || !boundedMarkdown(text) {
		return prose
	}
	// Do not query the terminal background. Those replies could consume
	// confirmation input. High contrast keeps the terminal's text colours.
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStyles(markdownStyle(!c.highContrast && os.Getenv("NO_COLOR") == "")),
		glamour.WithWordWrap(width),
		glamour.WithPreservedNewLines(),
		glamour.WithInlineTableLinks(true),
		// Preserve literal backslashes in code blocks. Glamour's unhighlighted
		// fallback applies prose escape handling; the noop formatter does not.
		glamour.WithChromaFormatter("noop"),
	)
	if err != nil {
		return prose
	}
	rendered, err := renderer.Render(prose)
	if err != nil || strings.TrimSpace(ansi.Strip(rendered)) == "" {
		return prose
	}
	return formatMarkdownLines(safeMarkdownOutput(rendered), width)
}

var listMarker = regexp.MustCompile(`^(?:[0-9]{1,9}\. |[•☐☑] )`)

func formatMarkdownLines(rendered string, width int) string {
	// Glamour pads each row and wraps a list as a single block. Align
	// continuations under the item's text. Leave indented code alone.
	lines := strings.Split(rendered, "\n")
	indent := 0
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
		plain := ansi.Strip(lines[i])
		switch {
		case plain == "" || strings.HasPrefix(plain, " "):
			indent = 0
		case listMarker.MatchString(plain):
			indent = ansi.StringWidth(listMarker.FindString(plain))
		case indent > 0 && width-indent >= 8:
			lines[i] = hanging(strings.Repeat(" ", indent), lines[i], width)
		}
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

func markdownStyle(colors bool) glamouransi.StyleConfig {
	style := styles.NoTTYStyleConfig
	style.Document.Margin = new(uint(0))
	style.Heading.Bold = new(true)
	style.H1.Prefix = "◆ "
	style.H2.Prefix = "▌ "
	style.H3.Prefix = "▎ "
	style.H4.Prefix = "▏ "
	style.H5.Prefix = "• "
	style.H6.Prefix = "· "
	style.Emph = glamouransi.StylePrimitive{Italic: new(true)}
	style.Strong = glamouransi.StylePrimitive{Bold: new(true)}
	style.Strikethrough = glamouransi.StylePrimitive{CrossedOut: new(true)}
	style.Code.StylePrimitive = glamouransi.StylePrimitive{Inverse: new(true)}
	style.CodeBlock.Theme = "github"
	style.CodeBlock.Margin = new(uint(0))
	style.CodeBlock.Indent = new(uint(2))
	style.BlockQuote.IndentToken = new("│ ")
	style.Link.Underline = new(true)
	if colors {
		style.Heading.Color = new(answerColor)
		style.Link.Color = new(actionColor)
		style.Code.StylePrimitive = glamouransi.StylePrimitive{Color: new(actionColor), Bold: new(true)}
		// The noop formatter preserves the exact example, including escapes.
		// Colour the block as a unit without applying a shell lexer.
		style.CodeBlock.BlockPrefix = accent(actionColor).String()
		style.CodeBlock.BlockSuffix = ansi.ResetStyle
	}
	style.Task.Ticked = "☑ "
	style.Task.Unticked = "☐ "
	style.Table.ColumnSeparator = new("│")
	style.Table.RowSeparator = new("─")
	style.Table.CenterSeparator = new("┼")
	return style
}

// Bound parsing and the rectangular expansion of ragged Markdown tables.
// Responses beyond these limits retain their original, sanitized text.
func boundedMarkdown(text string) bool {
	if len(text) > 32*1024 {
		return false
	}
	rows, columns := 0, 0
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) == "" {
			rows, columns = 0, 0
			continue
		}
		rows++
		columns = max(columns, strings.Count(line, "|")+1)
		if columns > 64 || rows*columns > 4096 {
			return false
		}
	}
	return true
}

// Keep renderer-generated SGR styling only. In particular, remove OSC links
// and any terminal controls decoded from Markdown entities or destinations.
// Destinations remain visible as text, and nothing here opens or fetches them.
func safeMarkdownOutput(text string) string {
	var out strings.Builder
	var state byte
	parser := ansi.NewParser()
	for len(text) > 0 {
		sequence, _, size, next := ansi.DecodeSequence(text, state, parser)
		if size == 0 {
			break
		}
		if strings.HasPrefix(sequence, "\x1b[") && parser.Command() == 'm' {
			out.WriteString(sequence)
		} else {
			out.WriteString(safeTerminalText(sequence))
		}
		text, state = text[size:], next
	}
	return out.String()
}
