// Package projectfiles supplies request-scoped, read-only tools for project questions.
package projectfiles

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/merefield/clai/pkg/tool"
)

const (
	Read     = "read_file"
	List     = "list_files"
	Search   = "search_files"
	MaxCalls = 8
)

func Reserved(name string) bool {
	return name == Read || name == List || name == Search
}

// Reader is inert until the application authorizes this request and calls Open.
type Reader struct {
	root    *os.Root
	private []privatePath
	calls   int
}

func (r *Reader) Open(directory string, privatePaths ...string) error {
	if r.root != nil {
		return errors.New("project is already open")
	}
	for _, name := range privatePaths {
		if name == "" {
			continue
		}
		absolute, err := filepath.Abs(name)
		if err != nil {
			return errUnavailable
		}
		info, err := os.Stat(absolute)
		if err != nil && !os.IsNotExist(err) {
			return errors.New("cannot determine private CLAI paths")
		}
		parent, err := os.Stat(filepath.Dir(absolute))
		if err != nil && !os.IsNotExist(err) {
			return errors.New("cannot determine private CLAI directory")
		}
		r.private = append(r.private, privatePath{name: absolute, initial: info, parent: parent})
	}
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() {
		return errUnavailable
	}
	root, err := os.OpenRoot(directory + directorySuffix)
	if err != nil {
		return errors.New("cannot open the project directory")
	}
	actual, err := root.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		root.Close()
		return errUnavailable
	}
	if r.excluded(nil, "", actual) {
		root.Close()
		return errors.New("run CLAI inside a project directory to share files")
	}
	r.root = root
	return nil
}

func (r *Reader) Remaining() int { return MaxCalls - r.calls }

func (r *Reader) Close() {
	if r.root != nil {
		r.root.Close()
		r.root = nil
	}
}

type operation struct {
	reader     *Reader
	definition tool.Definition
}

func (op operation) Definition() tool.Definition { return op.definition }

func (r *Reader) Tools() []tool.Tool {
	makeTool := func(name, description string, properties map[string]any, required ...string) tool.Tool {
		return operation{r, tool.Definition{
			Name: name, Description: description, Capabilities: []tool.Capability{tool.CapabilityLocalRead},
			Parameters: map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false},
		}}
	}
	file := map[string]any{"type": "string", "description": "Project-relative path with forward slashes."}
	line := map[string]any{"type": []string{"integer", "null"}, "description": "One-based inclusive line number, or null for the default."}
	directory := map[string]any{"type": "string", "description": "Project-relative directory, use . for the project root."}
	pattern := map[string]any{"type": []string{"string", "null"}, "description": "Optional filename glob such as *.md, defaults to *."}
	return []tool.Tool{
		makeTool(Read, "Read a UTF-8 project file. Start at line 1 by default. Continue at next_line for longer files.",
			map[string]any{"path": file, "start_line": line, "end_line": line}, "path"),
		makeTool(List, "List files and directories directly in a project directory.",
			map[string]any{"path": directory, "pattern": pattern}, "path"),
		makeTool(Search, "Find literal text, ignoring case, recursively under a project directory. Returns matching lines with paths and line numbers.",
			map[string]any{"path": directory, "pattern": pattern, "query": map[string]any{"type": "string"}}, "path", "query"),
	}
}

type readArgs struct {
	Path  string `json:"path"`
	Start *int   `json:"start_line"`
	End   *int   `json:"end_line"`
}

type scanArgs struct {
	Path    string `json:"path"`
	Pattern string `json:"pattern"`
	Query   string `json:"query"`
}

func (op operation) Execute(ctx context.Context, data json.RawMessage) (any, error) {
	r := op.reader
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.root == nil || r.calls >= MaxCalls {
		return nil, errors.New("project access unavailable or request limit reached")
	}
	r.calls++
	if len(data) > 4096 || !utf8.Valid(data) || !json.Valid(data) {
		return nil, errors.New("invalid or oversized arguments")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if op.definition.Name == Read {
		var args readArgs
		if err := decoder.Decode(&args); err != nil {
			return nil, errors.New("expected path and optional start_line and end_line")
		}
		return r.read(args)
	}
	var args scanArgs
	if err := decoder.Decode(&args); err != nil {
		return nil, errors.New("invalid project scan arguments")
	}
	if op.definition.Name == Search {
		if strings.TrimSpace(args.Query) == "" || len(args.Query) > 256 {
			return nil, errors.New("specify a nonempty search query of at most 256 bytes")
		}
	} else if args.Query != "" {
		return nil, errors.New("use search_files to search file contents")
	}
	if args.Pattern == "" {
		args.Pattern = "*"
	}
	if _, err := path.Match(args.Pattern, ""); err != nil || len(args.Pattern) > 128 || strings.ContainsAny(args.Pattern, `/\`) {
		return nil, errors.New("expected a filename glob without directory separators")
	}
	return r.scan(ctx, args)
}
