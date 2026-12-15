//go:build unix

package projectfiles

import "golang.org/x/sys/unix"

// A regular file may be replaced by a FIFO between Lstat and OpenFile.
// Never wait for a writer. Validate the opened handle before reading it.
const readFlags = unix.O_NONBLOCK | unix.O_NOCTTY

// Require directory traversal at the OS level even if the path is swapped
// for a FIFO between inspection and OpenRoot.
const directorySuffix = "/."
