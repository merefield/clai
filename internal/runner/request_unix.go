//go:build linux || darwin

package runner

import (
	"os"

	"golang.org/x/sys/unix"
)

// Use the same directory even when the wrapper clears TMPDIR. Never open
// an existing entry for registration. A file by itself has no authority.
func registerRequest(id string) (func(), error) {
	name := "/tmp/." + id
	f, err := os.OpenFile(name, os.O_RDONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	closeMarker := func() {
		if current, err := os.Lstat(name); err == nil && info != nil && os.SameFile(info, current) {
			_ = os.Remove(name)
		}
		f.Close()
	}
	if err == nil {
		lock := unix.Flock_t{Type: unix.F_RDLCK, Len: 1}
		err = unix.FcntlFlock(f.Fd(), unix.F_SETLK, &lock)
	}
	if err != nil {
		closeMarker()
		return nil, err
	}
	return closeMarker, nil
}

func activeRequest(pid int, started uint64) bool {
	f, err := os.OpenFile("/tmp/."+requestID(pid, started), os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	// Verify the kernel's lock owner. Stale files cannot block a new CLI.
	lock := unix.Flock_t{Type: unix.F_WRLCK, Len: 1}
	return unix.FcntlFlock(f.Fd(), unix.F_GETLK, &lock) == nil && lock.Type != unix.F_UNLCK && int(lock.Pid) == pid
}
