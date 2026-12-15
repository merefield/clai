//go:build unix

package ui

import "golang.org/x/sys/unix"

func disableEcho(fd uintptr) (func() error, error) {
	saved, err := unix.IoctlGetTermios(int(fd), getTermios)
	if err != nil {
		return nil, err
	}
	mode := *saved
	mode.Lflag &^= unix.ECHO | unix.ECHONL
	mode.Lflag |= unix.ICANON | unix.ISIG
	mode.Iflag |= unix.ICRNL
	if err := unix.IoctlSetTermios(int(fd), setTermios, &mode); err != nil {
		return nil, err
	}
	return func() error { return unix.IoctlSetTermios(int(fd), setTermios, saved) }, nil
}
