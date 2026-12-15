package projectfiles

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/merefield/clai/pkg/tool"
)

func writeFile(t *testing.T, root, name, body string) string {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return filename
}

func openTools(t *testing.T, root string, private ...string) *tool.Registry {
	t.Helper()
	reader := &Reader{}
	if err := reader.Open(root, private...); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reader.Close)
	tools, err := tool.NewRegistry(reader.Tools()...)
	if err != nil {
		t.Fatal(err)
	}
	return tools
}

func call[T any](t *testing.T, tools *tool.Registry, name, args string) T {
	t.Helper()
	result, err := tools.Execute(t.Context(), name, args)
	if err != nil {
		t.Fatalf("%s %s: %v", name, args, err)
	}
	var out T
	if err := json.Unmarshal([]byte(result), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestReadLongREADMEAndLineRanges(t *testing.T) {
	root := t.TempDir()
	tools := openTools(t, root)
	writeFile(t, root, "README.md", "\ufeffFirst line\n"+strings.Repeat("example\n", 199)+"go run ./cmd/web\nmore\n")
	first := call[excerpt](t, tools, Read, `{"path":"README.md"}`)
	if !first.Truncated || first.Next != 201 || first.Start != 1 || !strings.HasPrefix(first.Content, "First line") || strings.Contains(first.Content, "go run") {
		t.Fatalf("wrong first page: %+v", first)
	}
	last := call[excerpt](t, tools, Read, `{"path":"README.md","start_line":201,"end_line":null}`)
	if last.Truncated || last.Next != 0 || last.Content != "go run ./cmd/web\nmore\n" {
		t.Fatalf("wrong last page: %+v", last)
	}
	exact := call[excerpt](t, tools, Read, `{"path":"README.md","start_line":201,"end_line":201}`)
	if exact.Content != "go run ./cmd/web\n" || exact.Truncated {
		t.Fatalf("wrong inclusive range: %+v", exact)
	}
	writeFile(t, root, "escaped.md", strings.Repeat(strings.Repeat("<", 3000)+"\n", 3))
	escaped := call[excerpt](t, tools, Read, `{"path":"escaped.md"}`)
	if !escaped.Truncated || escaped.Next != 2 {
		t.Fatalf("encoded-size limit failed, next line %d", escaped.Next)
	}
}

func TestListAndSearch(t *testing.T) {
	root := t.TempDir()
	tools := openTools(t, root)
	writeFile(t, root, "README.md", "run ./app\n")
	writeFile(t, root, "docs/start.md", "setup\nRUN ./app\nRUN x/app\n")
	writeFile(t, root, "docs/extra.txt", "run ./app")
	writeFile(t, root, "docs/nested/guide.md", strings.Repeat("🎻", 208)+"run ./app"+strings.Repeat("🎵", 208))
	list := call[scanResult](t, tools, List, `{"path":"."}`)
	if len(list.Matches) != 2 || list.Matches[0].Path != "README.md" || !list.Matches[1].Directory || list.Matches[1].Path != "docs" {
		t.Fatalf("listing: %+v", list)
	}
	one := call[scanResult](t, tools, List, `{"path":"docs","pattern":"*.md"}`)
	if len(one.Matches) != 1 || one.Matches[0].Path != "docs/start.md" {
		t.Fatalf("filtered listing: %+v", one)
	}
	found := call[scanResult](t, tools, Search, `{"path":"docs","query":"run ./app","pattern":"*.md"}`)
	if len(found.Matches) != 2 || found.Matches[0].Line != 2 || found.Matches[0].Text != "RUN ./app" || found.Matches[1].Path != "docs/nested/guide.md" {
		t.Fatalf("literal scoped matches: %+v", found)
	}
	if text := found.Matches[1].Text; !utf8.ValidString(text) || strings.Contains(text, "�") || len(text) > 250 || !strings.Contains(text, "run ./app") {
		t.Errorf("broken clipped text: %q", text)
	}
}

func TestAllToolsExcludePrivatePaths(t *testing.T) {
	root := t.TempDir()
	private := writeFile(t, root, "custom-config.txt", "sensitive")
	history := writeFile(t, root, "state.json", "sensitive")
	writeFile(t, root, "README.md", "public")
	blocked := []string{".env", ".git/config", ".ssh/config", "src/.env.local", "private.PEM", "config/master.key", "id_rsa", "secrets.yml", "api-credentials.json", "clai.cfg", "node_modules/lib.js", "history_com.json"}
	for _, name := range blocked {
		writeFile(t, root, name, "sensitive")
	}
	for _, name := range append(blocked, "custom-config.txt", "state.json") {
		registry := openTools(t, root, private, history)
		if _, err := registry.Execute(t.Context(), Read, fmt.Sprintf(`{"path":%q}`, name)); err == nil {
			t.Errorf("read protected path %s", name)
		}
	}
	tools := openTools(t, root, private, history)
	result := call[scanResult](t, tools, Search, `{"path":".","query":"sensitive"}`)
	if len(result.Matches) != 0 {
		t.Fatalf("exposed private content: %+v", result)
	}
	list := call[scanResult](t, tools, List, `{"path":"."}`)
	for _, m := range list.Matches {
		if !m.Directory && m.Path != "README.md" {
			t.Errorf("exposed private filename: %v", m)
		}
	}
}

func TestNoLinkOrTraversalBypass(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "project")
	outside := writeFile(t, base, "data/doc.md", "sensitive")
	writeFile(t, root, ".env", "sensitive")
	for _, link := range []struct{ target, name string }{{outside, "outside"}, {"../data", "elsewhere"}, {".env", "inside"}} {
		if err := os.Symlink(link.target, filepath.Join(root, link.name)); err != nil {
			t.Skipf("cannot create symlink: %v", err)
		}
	}
	tools := openTools(t, root)
	for _, name := range []string{"outside", "elsewhere/doc.md", "inside", "../data/doc.md", outside} {
		data, _ := json.Marshal(map[string]string{"path": name})
		if _, err := tools.Execute(t.Context(), Read, string(data)); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	if _, err := tools.Execute(t.Context(), List, `{"path":"elsewhere"}`); err == nil {
		t.Error("listed a directory symlink")
	}
	if got := call[scanResult](t, tools, Search, `{"path":".","query":"sensitive"}`); len(got.Matches) != 0 {
		t.Errorf("search followed symlinks: %v", got)
	}
}

func TestProjectToolArgumentAndSizeLimits(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "f", "line\n")
	writeFile(t, root, "large", strings.Repeat("a", maxFileBytes+1))
	writeFile(t, root, "binary", "start\x00data")
	writeFile(t, root, "invalid", "\xff")
	for _, test := range []struct{ name, args string }{
		{Read, `{"path":"f","start_line":0}`},
		{Read, `{"path":"f","start_line":1,"end_line":0}`},
		{Read, `{"path":"f","start_line":2}`},
		{Read, `{"path":"f","other":"bad"}`},
		{Read, `{"path":"invalid"}`},
		{Read, `{"path":"binary"}`},
		{Read, `{"path":"large"}`},
		{Read, `{"path":"x/../f"}`},
		{Read, `{"path":"f:stream"}`},
		{Read, `{"path":"C:\\Windows\\file"}`},
		{Read, `{"path":"/etc/passwd"}`},
		{List, `{"path":"../"}`},
		{List, `{"path":".","pattern":"["}`},
		{Search, `{"path":".","query":""}`},
		{Search, `{"path":".","query":"a","pattern":"../*"}`},
		{Search, `{"path":".","query":"` + strings.Repeat("a", 4096) + `"}`},
	} {
		if _, err := openTools(t, root).Execute(t.Context(), test.name, test.args); err == nil {
			t.Errorf("accepted %s %s", test.name, test.args)
		}
	}
}

func TestSharedBudgetAndCancellation(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "f", strings.Repeat("match\n", 100))
	tools := openTools(t, root)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := tools.Execute(ctx, List, `{"path":"."}`); err == nil {
		t.Fatal("canceled call succeeded")
	}
	found := call[scanResult](t, tools, Search, `{"path":".","query":"match"}`)
	if !found.Truncated || len(found.Matches) != 64 {
		t.Fatalf("missing match limit: %+v", found)
	}
	for i := 1; i < MaxCalls; i++ {
		call[scanResult](t, tools, List, `{"path":"."}`)
	}
	if _, err := tools.Execute(t.Context(), Read, `{"path":"f"}`); err == nil {
		t.Fatal("read bypassed request limit")
	}
}

func TestPrivatePathsRemainBlockedAcrossAtomicSavesAndCreation(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	config := writeFile(t, root, "state/preferences.txt", "sensitive first")
	history := filepath.Join(root, "state", "previous.json")
	tools := openTools(t, root, filepath.Join("state", "preferences.txt"), history)
	if err := os.Link(config, filepath.Join(root, "state", "first-link")); err != nil {
		t.Fatal(err)
	}
	next := writeFile(t, root, "state/next", "sensitive replacement")
	if err := os.Rename(next, config); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(config, filepath.Join(root, "state", "new-link")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "state/previous.json", "sensitive history")
	writeFile(t, root, "state/preferences.txt.tmp.1234", "sensitive in-flight save")
	writeFile(t, root, "state/public.md", "public")
	for _, name := range []string{"preferences.txt", "previous.json", "first-link", "new-link", "preferences.txt.tmp.1234"} {
		if result, err := tools.Execute(t.Context(), Read, fmt.Sprintf(`{"path":"state/%s"}`, name)); err == nil {
			t.Fatalf("read %s after save: %s", name, result)
		}
	}
	list := call[scanResult](t, tools, List, `{"path":"state"}`)
	if len(list.Matches) != 1 || list.Matches[0].Path != "state/public.md" {
		t.Fatalf("private entries in listing: %+v", list)
	}
	search := call[scanResult](t, tools, Search, `{"path":".","query":"sensitive"}`)
	if len(search.Matches) != 0 || search.Skipped != 0 {
		t.Fatalf("searched private files: %+v", search)
	}
}

func TestTemporaryFilesOfSymlinkedPrivateParentsAreExcluded(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "project")
	dir := filepath.Join(root, "state")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Skipf("cannot create directory link: %v", err)
	}
	// Neither the private destination nor the temporary file exists at Open.
	registry := openTools(t, root, filepath.Join(alias, "options.cfg"))
	writeFile(t, root, "state/options.cfg.tmp.123456", "sensitive contents")
	writeFile(t, root, "docs/options.cfg.tmp.123456", "public contents")
	if result, err := registry.Execute(t.Context(), Read, `{"path":"state/options.cfg.tmp.123456"}`); err == nil {
		t.Fatalf("read private temporary file through another parent name: %s", result)
	}
	if result := call[scanResult](t, registry, List, `{"path":"state"}`); len(result.Matches) != 0 {
		t.Fatalf("listed private temporary file: %+v", result)
	}
	found := call[scanResult](t, registry, Search, `{"path":".","query":"contents"}`)
	if len(found.Matches) != 1 || found.Matches[0].Text != "public contents" {
		t.Fatalf("expected only the unrelated public file: %+v", found)
	}
}
