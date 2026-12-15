package app

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/merefield/clai/internal/model"
	"github.com/merefield/clai/internal/ui"
	"mvdan.cc/sh/v3/syntax"
)

// ErrVerification signals a non-passing check whose verdict was already shown.
var ErrVerification = errors.New("verification did not pass")

// Kept outside the task text, model messages and persisted history. A nil
// result means the runner was never invoked, even if the agent gave a summary.
type agentCheck struct {
	command string
	result  *model.CommandResult
}

// Validate before the task can incur charges or make changes. Unlike a model
// proposal, a user-supplied check must never be expanded or sent for repair.
func (a *Application) validateCheck(ctx context.Context, command string) error {
	if !utf8.ValidString(command) {
		return errors.New("--check must be valid UTF-8 so the command can be displayed exactly")
	}
	tree, err := checkAgentCommand(command)
	if err != nil {
		return fmt.Errorf("--check: %w", err)
	}
	if tree != nil && !foregroundCheck(tree.Stmts) {
		return errors.New("--check needs a foreground command. Run the check directly or wait for its exit status")
	}
	diagnostic, err := a.Runner.CheckSyntax(ctx, command)
	if err != nil {
		return fmt.Errorf("could not start verification syntax check: %w", err)
	}
	if diagnostic != "" {
		a.UI.Error(diagnostic)
		return errors.New("--check has invalid Bash syntax")
	}
	return nil
}

// Bash can return zero for an empty script or immediately after starting
// a background job. An explicit wait at the end can supply a real status.
func foregroundCheck(stmts []*syntax.Stmt) bool {
	if len(stmts) == 0 {
		return false
	}
	for last := stmts[len(stmts)-1]; last != nil && !last.Background; {
		switch cmd := last.Cmd.(type) {
		case *syntax.Block:
			return foregroundCheck(cmd.Stmts)
		case *syntax.Subshell:
			return foregroundCheck(cmd.Stmts)
		case *syntax.BinaryCmd:
			last = cmd.Y
		case *syntax.TimeClause:
			last = cmd.Stmt
		case *syntax.CoprocClause:
			return false
		default:
			return true
		}
	}
	return false
}

func (a *Application) runAgentCheck(ctx context.Context, query string, check *agentCheck) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	reply := model.Reply{
		Command: check.command,
		Info:    "Run your --check command once in the original directory.",
	}
	// There is no model risk label for a user-supplied check. Require an
	// explicit yes even when the auditor is confident the command is safe.
	uncertain, err := a.auditRisk(ctx, query, &reply)
	if err != nil {
		return err
	}
	if a.SystemOne == nil || uncertain {
		reply.Risk = model.RiskDanger
		reply.Info += " Unclassified checks use danger-zone approval."
	}
	a.UI.Command("Verification", reply)
	check.result, err = a.reviewAndRun(ctx, query, &reply, commandReview{verification: true})
	return err
}

// Report once at the request boundary so early stops, including declining
// initial consent, cannot look like a passing check to the caller.
func (c *agentCheck) report(console *ui.Console, err error) error {
	switch r := c.result; {
	case r == nil:
		console.Info("Verification · Not run")
	case err != nil || r.Interrupted || r.ExitCode < 0:
		// With a result the only returned error is context cancellation.
		console.Error("Verification · Interrupted")
	case r.StartError != nil:
		console.Error("Verification · Could not start — " + r.StartError.Error())
	case r.RunError != nil:
		console.Error("Verification · Could not complete — " + r.RunError.Error())
	case r.ExitCode != 0:
		console.Error(fmt.Sprintf("Verification · Failed (exit %d)", r.ExitCode))
	default:
		console.OK("Verification · Passed (exit 0)")
		return nil
	}
	// Queue a requested handoff, but keep an unverified task from satisfying
	// an outer shell condition such as "clai --agent --check ... && ...".
	if errors.Is(err, ErrShellHandoff) {
		return errors.Join(err, ErrVerification)
	}
	if err != nil {
		return err
	}
	return ErrVerification
}
