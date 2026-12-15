package projectfiles

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"strings"

	"github.com/merefield/clai/pkg/tool"
)

type excerpt struct {
	Path      string `json:"path"`
	Start     int    `json:"start_line"`
	Content   string `json:"content"`
	Next      int    `json:"next_line,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

// Account for JSON escaping as well as the registry's encoded result limit.
func encodedSize(value any) int {
	b, _ := json.Marshal(value)
	return len(b)
}

func (r *Reader) read(args readArgs) (excerpt, error) {
	out := excerpt{Path: args.Path, Start: 1}
	if args.Start != nil {
		out.Start = *args.Start
	}
	if out.Start < 1 || (args.End != nil && *args.End < out.Start) {
		return out, errors.New("expected positive line numbers with end_line >= start_line")
	}
	if !fs.ValidPath(args.Path) || len(args.Path) > maxPathBytes {
		return out, errUnavailable
	}
	parent, name := path.Split(args.Path)
	dir, err := r.directory(path.Clean(parent))
	if err != nil {
		return out, err
	}
	defer dir.Close()
	info, err := r.entry(dir, name)
	if err != nil {
		return out, err
	}
	budget := maxFileBytes
	text, err := readText(dir, name, info, &budget)
	if err != nil {
		return out, err
	}

	size := encodedSize(out) + 128
	line := 0
	var content strings.Builder
	for part := range strings.SplitAfterSeq(text, "\n") {
		if part == "" {
			break
		}
		line++
		if line < out.Start {
			continue
		}
		if args.End != nil && line > *args.End {
			break
		}
		size += encodedSize(part)
		if size > tool.MaxResultBytes || line-out.Start >= 200 {
			if line == out.Start {
				return out, errors.New("line too long to display, try search_files or skip this line")
			}
			out.Truncated, out.Next = true, line
			break
		}
		content.WriteString(part)
	}
	if out.Start > 1 && out.Start > line {
		return out, errors.New("start_line is past the end of the file")
	}
	out.Content = content.String()
	return out, nil
}
