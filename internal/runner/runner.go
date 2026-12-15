package runner

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/merefield/clai/internal/model"
	"github.com/merefield/clai/internal/shellintegration"
)

const (
	// MaxCapturedStreamBytes bounds the memory retained for each command stream.
	// Command output is still streamed to the terminal without this limit.
	MaxCapturedStreamBytes = 256 * 1024
	// MaxSharedStreamBytes bounds each stream sent back to an LLM.
	MaxSharedStreamBytes = 64 * 1024
)

const truncationMarker = "[earlier output truncated]\n"

var errInterrupted = errors.New("command interrupted")

type Runner interface {
	CheckSyntax(context.Context, string) (diagnostic string, err error)
	Run(context.Context, string, RunOptions) model.CommandResult
}

type RunOptions struct {
	Edited bool
	Agent  bool
	// BeforeOutput runs once per non-silent command, before either stream
	// reaches the terminal. The notice is never part of the captured result.
	BeforeOutput func()
}

type Bash struct {
	// A file is inherited directly, avoiding a copying goroutine that could
	// consume later CLAI input after the child has exited.
	Stdin  *os.File
	Stdout io.Writer
	Stderr io.Writer
}

type outputNotice func()

func (notify outputNotice) Write(p []byte) (int, error) {
	if len(p) > 0 {
		notify()
	}
	return len(p), nil
}

func (r Bash) Run(ctx context.Context, command string, options RunOptions) model.CommandResult {
	stdout := newTailWriter(MaxCapturedStreamBytes)
	stderr := newTailWriter(MaxCapturedStreamBytes)
	cmd := exec.CommandContext(ctx, "bash", "-o", "errexit", "-o", "pipefail", "-c", "--", command)
	cmd.Env = shellintegration.WithoutHandoffEnvironment(os.Environ())
	configureCommand(cmd)
	if r.Stdin != nil {
		cmd.Stdin = r.Stdin
	}
	cmd.Stdout = io.MultiWriter(writerOrDiscard(r.Stdout), stdout)
	cmd.Stderr = io.MultiWriter(writerOrDiscard(r.Stderr), stderr)
	if options.BeforeOutput != nil {
		notice := outputNotice(sync.OnceFunc(options.BeforeOutput))
		cmd.Stdout = io.MultiWriter(notice, cmd.Stdout)
		cmd.Stderr = io.MultiWriter(notice, cmd.Stderr)
	}
	restore, err := prepareTerminal(cmd, r.Stdin)
	if err != nil {
		return model.CommandResult{Command: command, ExitCode: 1, Stderr: err.Error(), Edited: options.Edited, StartError: err}
	}
	err = runPrepared(cmd, options.Agent)
	// A successful shell can leave a background descendant holding its output
	// pipes open. WaitDelay closes those pipes and reports ErrWaitDelay; the
	// command itself still succeeded in that case.
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		err = nil
	}
	if restoreErr := restore(); restoreErr != nil {
		err = errors.Join(err, restoreErr)
		_, _ = stderr.Write([]byte(restoreErr.Error()))
	}
	result := model.CommandResult{Command: command, Edited: options.Edited}
	if err != nil {
		var exit *exec.ExitError
		switch {
		case errors.Is(err, errInterrupted):
			result.ExitCode, result.Interrupted = 130, true
		case errors.As(err, &exit):
			result.ExitCode = exit.ExitCode()
			result.Interrupted = result.ExitCode < 0
		default:
			result.ExitCode = 1
			if cmd.Process == nil {
				result.StartError = err
			} else {
				result.RunError = err
			}
			if stderr.Len() == 0 {
				_, _ = stderr.Write([]byte(err.Error()))
			}
		}
	}
	result.Stdout, result.Stderr = stdout.String(), stderr.String()
	return result
}

func TailLines(value string, maximum int) string {
	return TailOutput(value, maximum, 0)
}

// TailOutput keeps the newest complete lines and bytes from a captured stream.
// It preserves a single truncation notice even when the runner already bounded
// the captured value.
func TailOutput(value string, maximumLines, maximumBytes int) string {
	if maximumLines < 1 || value == "" {
		return ""
	}
	truncated := strings.HasPrefix(value, truncationMarker)
	value = strings.TrimPrefix(value, truncationMarker)
	value = strings.TrimSuffix(value, "\n")
	lines := strings.Split(value, "\n")
	if len(lines) > maximumLines {
		truncated = true
		value = strings.Join(lines[len(lines)-maximumLines:], "\n")
	}
	if maximumBytes > 0 {
		value = string(bytes.ToValidUTF8([]byte(value), []byte("\uFFFD")))
		allowance := maximumBytes
		if truncated {
			allowance -= len(truncationMarker)
		}
		if allowance < 0 {
			allowance = 0
		}
		if len(value) > allowance {
			truncated = true
			allowance = maximumBytes - len(truncationMarker)
			if allowance < 0 {
				allowance = 0
			}
			value = validUTF8Tail(value, allowance)
		}
	}
	if truncated {
		return truncationMarker + value
	}
	return value
}

type tailWriter struct {
	limit     int
	data      []byte
	truncated bool
}

func newTailWriter(limit int) *tailWriter {
	return &tailWriter{limit: limit}
}

func (w *tailWriter) Write(p []byte) (int, error) {
	written := len(p)
	if w.limit <= 0 {
		w.truncated = w.truncated || written > 0
		return written, nil
	}
	if len(p) >= w.limit {
		w.data = append(w.data[:0], p[len(p)-w.limit:]...)
		w.truncated = true
		return written, nil
	}
	if excess := len(w.data) + len(p) - w.limit; excess > 0 {
		copy(w.data, w.data[excess:])
		w.data = w.data[:len(w.data)-excess]
		w.truncated = true
	}
	w.data = append(w.data, p...)
	return written, nil
}

func (w *tailWriter) Len() int {
	return len(w.data)
}

func (w *tailWriter) String() string {
	value := validUTF8Tail(string(w.data), w.limit)
	if w.truncated {
		return truncationMarker + value
	}
	return value
}

func validUTF8Tail(value string, maximum int) string {
	if maximum <= 0 {
		return ""
	}
	valid := bytes.ToValidUTF8([]byte(value), []byte("\uFFFD"))
	if len(valid) <= maximum {
		return string(valid)
	}
	start := len(valid) - maximum
	for start < len(valid) && !utf8.RuneStart(valid[start]) {
		start++
	}
	return string(valid[start:])
}

func writerOrDiscard(writer io.Writer) io.Writer {
	if writer == nil {
		return io.Discard
	}
	return writer
}
