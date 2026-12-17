//go:build unix

package update

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateUsesEmbeddedUnixInstaller(t *testing.T) {
	asRelease(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "my clai ' $name")
	if err := os.WriteFile(target, []byte("original"), 0755); err != nil {
		t.Fatal(err)
	}
	// Stop at the first download. The standalone installer tests cover
	// extraction, verification, staging, rollback and other platforms.
	curl := `#!/bin/sh
set -eu
for arg do url=$arg; done
printf '%s\n' "$url" "$CLAI_BIN_NAME" >&2
exit 7
`
	if err := os.WriteFile(filepath.Join(dir, "curl"), []byte(curl), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("CLAI_BIN_DIR", "/not-the-target")
	t.Setenv("CLAI_BIN_NAME", "other")
	t.Setenv("CLAI_GITHUB_URL", "http://mirror.invalid")
	t.Setenv("CLAI_REPOSITORY", "other/project")
	var out, errOut bytes.Buffer
	err := updateCopy(t.Context(), "v1.0.0", "v1.1.0", target, targetInfo(t, target), false, &out, &errOut)
	if err == nil || !strings.Contains(errOut.String(), "https://github.com/merefield/clai/releases/download/v1.1.0/clai_1.1.0_") ||
		!strings.Contains(errOut.String(), filepath.Base(target)) || strings.Contains(out.String(), "Updated to") {
		t.Fatalf("wrong installer invocation: %v // %s // %s", err, out.String(), errOut.String())
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "original" {
		t.Fatalf("failed update changed the binary: %s %v", got, err)
	}
}
