package projectfiles

import (
	"context"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/merefield/clai/pkg/tool"
)

const (
	maxEntries     = 2048
	maxSearchBytes = 8 << 20
)

type match struct {
	Path      string `json:"path"`
	Directory bool   `json:"directory,omitempty"`
	Line      int    `json:"line,omitempty"`
	Text      string `json:"text,omitempty"`
}

type scanResult struct {
	Matches   []match `json:"matches"`
	Truncated bool    `json:"truncated,omitempty"`
	Skipped   int     `json:"skipped,omitempty"`
	size      int
}

func (s *scanResult) add(item match) bool {
	s.size += encodedSize(item) + 1
	if len(s.Matches) >= 64 || s.size > tool.MaxResultBytes-128 {
		s.Truncated = true
		return false
	}
	s.Matches = append(s.Matches, item)
	return true
}

func (r *Reader) scan(ctx context.Context, args scanArgs) (scanResult, error) {
	out := scanResult{Matches: []match{}}
	var query *regexp.Regexp
	if args.Query != "" {
		query = regexp.MustCompile("(?i)" + regexp.QuoteMeta(args.Query))
	}
	// Search breadth first so a large subtree cannot hide the root README.
	queue := []string{args.Path}
	remaining, budget := maxEntries, maxSearchBytes
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		current := queue[0]
		queue = queue[1:]
		dir, err := r.directory(current)
		if err != nil {
			if current == args.Path {
				return out, err
			}
			out.Skipped++
			continue
		}
		entries, err := directoryEntries(dir, remaining)
		if err != nil {
			dir.Close()
			if current == args.Path {
				return out, err
			}
			out.Skipped++
			continue
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				dir.Close()
				return out, err
			}
			if remaining == 0 || budget <= 0 {
				out.Truncated = true
				break
			}
			remaining--
			name := entry.Name()
			file := path.Join(current, name)
			info, err := r.entry(dir, name)
			if err != nil || len(file) > maxPathBytes {
				continue
			}
			if query != nil && info.IsDir() {
				queue = append(queue, file)
				continue
			}
			if ok, _ := path.Match(args.Pattern, name); !ok {
				continue
			}
			if query == nil {
				if !out.add(match{Path: file, Directory: info.IsDir()}) {
					break
				}
				continue
			}
			text, err := readText(dir, name, info, &budget)
			if err != nil {
				out.Skipped++
				continue
			}
			if !out.search(file, text, query) {
				break
			}
		}
		dir.Close()
		if out.Truncated {
			break
		}
	}
	return out, nil
}

func directoryEntries(dir *os.Root, limit int) ([]os.DirEntry, error) {
	f, err := dir.Open(".")
	if err != nil {
		return nil, errUnavailable
	}
	defer f.Close()
	entries, err := f.ReadDir(limit + 1)
	if err != nil && err != io.EOF {
		return nil, errUnavailable
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, nil
}

func (s *scanResult) search(file, text string, query *regexp.Regexp) bool {
	line := 0
	for part := range strings.SplitSeq(text, "\n") {
		line++
		if pos := query.FindStringIndex(part); pos != nil {
			left, right := max(0, pos[0]-120), min(len(part), pos[1]+120)
			for !utf8.RuneStart(part[left]) {
				left++
			}
			for right < len(part) && !utf8.RuneStart(part[right]) {
				right--
			}
			if !s.add(match{Path: file, Line: line, Text: part[left:right]}) {
				return false
			}
		}
	}
	return true
}
