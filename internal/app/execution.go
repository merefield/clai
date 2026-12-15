package app

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/merefield/clai/internal/model"
	"github.com/merefield/clai/internal/runner"
)

type commandReview struct {
	forceConfirm bool
	verification bool // Always require approval and preserve the exact command.
}

// All command paths use this gate. Edits update the caller's proposal so the
// agent sees the reviewed command and risk, without any discarded values.
// A nil result (handoff, refusal, interruption or EOF) must end the task.
func (a *Application) reviewAndRun(ctx context.Context, query string, reply *model.Reply, review commandReview) (*model.CommandResult, error) {
	agent := a.requestContext != nil && a.requestContext.agent != nil
	edited := false
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if runner.TerminalCommand(reply.Command) {
			return nil, a.offerTerminal(ctx, reply.Command, false)
		}
		if !review.verification && !edited && !review.forceConfirm && !RequiresConfirmation(reply.Risk, a.Config.RiskAppetite) {
			break
		}
		prompt := "execute command? [y/e/c/t/N] (c: copy, t: return to shell): "
		if review.verification {
			prompt = "run verification? [y/c/t/N] (c: copy, t: return to shell): "
		}
		choice, err := a.commandChoice(ctx, prompt, reply.Command)
		if errors.Is(err, io.EOF) {
			a.UI.Cancel()
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		switch choice {
		case "t":
			return nil, a.handoffCommand(reply.Command)
		case "e":
			if review.verification {
				a.UI.Info("The verification command is fixed by --check. Run a new task to change it.")
				return nil, nil
			}
			value, err := a.UI.PromptContext(ctx, "edit command ["+reply.Command+"]: ")
			if errors.Is(err, io.EOF) {
				a.UI.Cancel()
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			// In a multi-step task an empty edit must never double as
			// approval of the original command.
			if agent && value == "" {
				continue
			}
			edited = true
			if value != "" {
				diagnostic, err := a.Runner.CheckSyntax(ctx, value)
				if err != nil {
					return nil, fmt.Errorf("check edited command syntax: %w", err)
				}
				if diagnostic != "" {
					a.UI.Error(diagnostic)
					return nil, fmt.Errorf("edited command has invalid Bash syntax")
				}
				reply.Command = value
				if agent {
					if _, err := checkAgentCommand(value); err != nil {
						return nil, err
					}
					// A changed command has no fresh provider risk label. Keep
					// the original floor, audit it and require explicit approval.
					reply.Info = "Edited command. Review before continuing the task."
					if a.SystemOne == nil {
						reply.Risk = model.RiskDanger
					}
					review.forceConfirm, err = a.auditRisk(ctx, query, reply)
					if err != nil {
						return nil, err
					}
					a.UI.Command("Edited command", *reply)
					continue
				}
				if a.History != nil {
					a.History.RecordCommand(value)
				}
			}
		case "y":
		default:
			a.UI.Cancel()
			return nil, nil
		}
		if (reply.Risk == model.RiskDanger || (review.forceConfirm && edited)) && a.Config.ConfirmDangerousCommands {
			confirm, err := a.commandChoice(ctx, "danger zone command, are you sure? [y/c/N] (c: copy): ", reply.Command)
			if errors.Is(err, io.EOF) {
				a.UI.Cancel()
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			if confirm != "y" {
				a.UI.Cancel()
				return nil, nil
			}
		}
		break
	}
	if runner.TerminalCommand(reply.Command) {
		return nil, a.offerTerminal(ctx, reply.Command, false)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Register only at the point of execution. Keep the guard between agent
	// steps until the task ends, even while waiting on the next model reply.
	if !agent || a.requestContext.agent.unregister == nil {
		unregister, err := runner.RegisterExecution()
		if err != nil {
			return nil, err
		}
		if agent {
			a.requestContext.agent.unregister = unregister
		} else {
			defer unregister()
		}
	}
	result := a.Runner.Run(ctx, reply.Command, runner.RunOptions{
		Edited: edited, Agent: agent, BeforeOutput: a.UI.CommandOutput(),
	})
	if review.verification {
		// Preserve interruptions and launch failures for the final verdict.
		return &result, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if agent && (result.ExitCode < 0 || result.ExitCode == 130) {
		a.UI.Cancel()
		return nil, nil
	}
	a.UI.CommandStatus(commandFailure(result))
	return &result, nil
}

// Only report an exit code if it actually came from the shell.
func commandFailure(result model.CommandResult) string {
	switch {
	case result.Interrupted || result.ExitCode < 0:
		return "Interrupted"
	case result.StartError != nil:
		return "Could not start — " + result.StartError.Error()
	case result.RunError != nil:
		return "Could not complete — " + result.RunError.Error()
	case result.ExitCode != 0:
		return fmt.Sprintf("Failed (exit %d)", result.ExitCode)
	default:
		return ""
	}
}
