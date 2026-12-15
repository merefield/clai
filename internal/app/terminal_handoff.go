package app

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/merefield/clai/internal/shellintegration"
)

// ErrShellHandoff tells the executable to signal an explicitly selected,
// successfully written handoff to its parent wrapper instead of normal success.
var ErrShellHandoff = errors.New("shell handoff prepared")

func (a *Application) offerTerminal(ctx context.Context, command string, failed bool) error {
	a.UI.Info("This command appears to need a full terminal. CLAI captures output through pipes and cannot provide that interface.")
	if failed {
		a.UI.Info("The command may have partially completed. Review it before running it again; CLAI will not retry it automatically.")
	}
	for {
		choice, err := a.UI.ChoiceContext(ctx, "return to your shell with this command? [c/t/N] (c: copy and exit, t: hand off): ")
		if errors.Is(err, io.EOF) {
			return a.displayTerminalCommand(command)
		}
		if err != nil {
			return err
		}
		switch choice {
		case "c":
			if err := a.copyCommand(ctx, command); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				a.UI.Error(err.Error())
				continue
			}
			a.exitToShell = true
			return nil
		case "t":
			return a.handoffCommand(command)
		default:
			a.UI.Cancel()
			return nil
		}
	}
}

func (a *Application) handoffCommand(command string) error {
	if path := os.Getenv(shellintegration.HandoffFileEnv); path != "" {
		// Preserve Bash semantics when the parent shell is zsh. The wrapper
		// inserts this text for review and never evaluates it itself.
		pending := "bash -o errexit -o pipefail -c "
		if strings.HasPrefix(command, "-") || strings.HasPrefix(command, "+") {
			pending += "-- "
		}
		pending += shellintegration.Quote(command)
		if err := shellintegration.WriteHandoff(path, pending); err == nil {
			a.UI.Info("Returning to your shell. The command has not been executed by this handoff; review it before pressing Enter.")
			a.exitToShell = true
			return ErrShellHandoff
		} else {
			a.UI.Error("Could not prepare shell handoff: " + err.Error())
		}
	}
	return a.displayTerminalCommand(command)
}

func (a *Application) displayTerminalCommand(command string) error {
	a.UI.Info("Without Bash/zsh handoff integration, copy this command and run it directly in Bash after CLAI exits.")
	a.UI.Plain(command + "\n")
	a.exitToShell = true
	return nil
}
