package projectfiles

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxFileBytes = 1 << 20
	maxPathBytes = 512
)

var errUnavailable = errors.New("path is unavailable or excluded from project reading")

type privatePath struct {
	name    string
	initial os.FileInfo
	parent  os.FileInfo
}

// Atomic saves use <base>.tmp.<random>. The temporary file has its own
// identity and can exist before the destination does. Match its directory
// through both the original and current spelling of a symlinked parent.
func (p privatePath) matchesName(dir *os.Root, name string) bool {
	base := filepath.Base(p.name)
	if !strings.EqualFold(name, base) && !strings.HasPrefix(strings.ToLower(name), strings.ToLower(base)+".tmp.") {
		return false
	}
	parent := filepath.Dir(p.name)
	if strings.EqualFold(filepath.Clean(dir.Name()), parent) {
		return true
	}
	actual, err := dir.Stat(".")
	if err != nil || (p.parent != nil && os.SameFile(p.parent, actual)) {
		return true
	}
	current, err := os.Stat(parent)
	if err != nil {
		return !os.IsNotExist(err)
	}
	return os.SameFile(current, actual)
}

// Config and history are saved by atomic rename. Protect the pathname even
// before creation, and the original and current file identities for aliases.
func (r *Reader) excluded(dir *os.Root, name string, info os.FileInfo) bool {
	for _, p := range r.private {
		if (dir != nil && p.matchesName(dir, name)) || (p.initial != nil && os.SameFile(p.initial, info)) {
			return true
		}
		current, err := os.Stat(p.name)
		if err != nil {
			if !os.IsNotExist(err) {
				return true
			}
			continue
		}
		if os.SameFile(current, info) {
			return true
		}
	}
	return false
}

// Use the same exclusions for discovery, searching and direct reads. A model
// may guess a filename even if it never appeared in a directory listing.
func allowedName(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") || strings.ContainsAny(name, `/\:`) ||
		strings.HasSuffix(name, ".") || strings.TrimSpace(name) != name || !filepath.IsLocal(name) ||
		!utf8.ValidString(name) || strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return false
	}
	name = strings.ToLower(name)
	switch name {
	case "node_modules", "vendor", "__pycache__", "clai.cfg", "history_com.json", "env", "netrc", "kubeconfig":
		return false
	}
	for _, marker := range []string{"secret", "credential", "password", "private_key", "private-key", "id_rsa", "id_ed25519", "id_ecdsa", "id_dsa"} {
		if strings.Contains(name, marker) {
			return false
		}
	}
	switch path.Ext(name) {
	case ".env", ".key", ".pem", ".p12", ".pfx", ".jks", ".keystore", ".kdbx", ".gpg", ".asc", ".tfstate":
		return false
	}
	return true
}

func (r *Reader) entry(root *os.Root, name string) (os.FileInfo, error) {
	if !allowedName(name) {
		return nil, errUnavailable
	}
	info, err := root.Lstat(name)
	if err != nil || !(info.IsDir() || info.Mode().IsRegular()) {
		return nil, errUnavailable
	}
	if r.excluded(root, name, info) {
		return nil, errUnavailable
	}
	return info, nil
}

// Descend one component at a time. Each child is confined to its parent.
// Check identities after opening so a swapped link cannot alias a hidden file.
func (r *Reader) directory(name string) (*os.Root, error) {
	if !fs.ValidPath(name) || len(name) > maxPathBytes {
		return nil, errUnavailable
	}
	dir, err := r.root.OpenRoot(".")
	if err != nil {
		return nil, errUnavailable
	}
	if name == "." {
		return dir, nil
	}
	for part := range strings.SplitSeq(name, "/") {
		info, err := r.entry(dir, part)
		if err != nil || !info.IsDir() {
			dir.Close()
			return nil, errUnavailable
		}
		child, err := dir.OpenRoot(part + directorySuffix)
		dir.Close()
		if err != nil {
			return nil, errUnavailable
		}
		actual, err := child.Stat(".")
		if err != nil || !os.SameFile(info, actual) {
			child.Close()
			return nil, errUnavailable
		}
		dir = child
	}
	return dir, nil
}

func readText(dir *os.Root, name string, info os.FileInfo, remaining *int) (string, error) {
	if !info.Mode().IsRegular() || info.Size() > int64(min(maxFileBytes, *remaining)) {
		return "", errors.New("expected a regular text file up to 1 MiB within the remaining budget")
	}
	f, err := dir.OpenFile(name, os.O_RDONLY|readFlags, 0)
	if err != nil {
		return "", errUnavailable
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(info, actual) {
		return "", errUnavailable
	}
	limit := min(maxFileBytes, *remaining)
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	*remaining -= len(data)
	if err != nil || len(data) > limit || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", errors.New("expected a UTF-8 text file within the size limit")
	}
	return strings.TrimPrefix(string(data), "\ufeff"), nil
}
