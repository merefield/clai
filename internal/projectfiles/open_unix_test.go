//go:build unix

package projectfiles

import (
	"errors"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestReadRejectsFileSwappedForFIFOWithoutWriter(t *testing.T) {
	root := t.TempDir()
	name := writeFile(t, root, "README.md", "old file")
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	before, err := dir.Lstat("README.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(name, name+".old"); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(name, 0o600); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		budget := maxFileBytes
		_, err := readText(dir, "README.md", before, &budget)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errUnavailable) {
			t.Errorf("expected a refused read, got %v", err)
		}
	case <-time.After(2 * time.Second):
		// Release a blocked open even if the implementation regresses.
		if fd, err := unix.Open(name, unix.O_RDWR|unix.O_NONBLOCK, 0); err == nil {
			unix.Close(fd)
		}
		t.Fatal("file read blocked waiting for a FIFO writer")
	}
}
