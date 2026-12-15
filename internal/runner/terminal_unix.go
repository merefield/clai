//go:build unix

package runner

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// Unix sends Ctrl+C to the foreground process group, which excludes CLAI.
// Give it a leader that waits on a private pipe, never on the user command.
// This lets its interrupt trap run even if the command ignores SIGINT.
func runPrepared(cmd *exec.Cmd, agent bool) error {
	if !agent || !cmd.SysProcAttr.Foreground {
		return cmd.Run()
	}
	const observe = `trap 'printf I; exit 130' INT; printf R; IFS= read -r _ || :`
	observer := exec.Command(cmd.Path, "--noprofile", "--norc", "-p", "-c", observe)
	observer.Env = []string{}
	observer.SysProcAttr = cmd.SysProcAttr
	stop, err := observer.StdinPipe()
	if err != nil {
		return err
	}
	defer stop.Close()
	events, err := observer.StdoutPipe()
	if err != nil {
		return err
	}
	defer events.Close()
	if err := observer.Start(); err != nil {
		return err
	}
	// Wait until the trap is installed before starting any user code.
	var b [1]byte
	if _, err := io.ReadFull(events, b[:]); err != nil || b[0] != 'R' {
		stop.Close()
		_ = observer.Wait()
		return errInterrupted
	}
	group := observer.Process.Pid
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: group}
	stopped := make(chan bool, 1)
	go func() {
		n, _ := events.Read(b[:])
		if n != 0 {
			// The terminal already sent SIGINT. Give the entire group time
			// to flush and clean up, even if the shell exits before its
			// children. Retain the unreaped leader to prevent PID reuse.
			time.Sleep(500 * time.Millisecond)
			_ = syscall.Kill(-group, syscall.SIGTERM)
			time.Sleep(250 * time.Millisecond)
			_ = syscall.Kill(-group, syscall.SIGKILL)
		}
		stopped <- n != 0
	}()
	// Start the original Bash argv directly with its normal stdin and
	// signal dispositions. Wait for both children before restoring the tty.
	err = cmd.Run()
	stop.Close()
	interrupted := <-stopped
	if observer.Wait() != nil || interrupted {
		return errInterrupted
	}
	return err
}

func prepareTerminal(cmd *exec.Cmd, input *os.File) (func() error, error) {
	noop := func() error { return nil }
	if input == nil || !term.IsTerminal(int(input.Fd())) {
		return noop, nil
	}
	fd := int(input.Fd())
	group, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
	if err != nil {
		return nil, fmt.Errorf("read terminal foreground group: %w", err)
	}
	if group != syscall.Getpgrp() {
		return nil, fmt.Errorf("CLAI must own the foreground terminal before running an interactive command")
	}
	state, err := term.GetState(fd)
	if err != nil {
		return nil, fmt.Errorf("read terminal state: %w", err)
	}
	// The child sets its foreground group before exec, avoiding a race where
	// its first terminal read could receive SIGTTIN.
	cmd.SysProcAttr.Foreground = true
	// Foreground uses a parent fd before stdin remapping, unlike Setctty.
	cmd.SysProcAttr.Ctty = fd
	return func() error {
		// Reclaiming the terminal from a background group can raise SIGTTOU.
		// Ignore it at the OS level: a handler is insufficient for an orphaned
		// background group. CLAI does not otherwise subscribe to SIGTTOU.
		ignored := signal.Ignored(syscall.SIGTTOU)
		signal.Ignore(syscall.SIGTTOU)
		if !ignored {
			defer signal.Reset(syscall.SIGTTOU)
		}
		groupErr := unix.IoctlSetPointerInt(fd, unix.TIOCSPGRP, group)
		stateErr := term.Restore(fd, state)
		if err := errors.Join(groupErr, stateErr); err != nil {
			return fmt.Errorf("restore terminal: %w", err)
		}
		return nil
	}, nil
}
