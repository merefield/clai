package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/merefield/clai/internal/app"
	"github.com/merefield/clai/internal/runner"
	"github.com/merefield/clai/internal/shellintegration"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := newRootCommand(ctx).ExecuteContext(ctx); err != nil {
		if errors.Is(err, app.ErrShellHandoff) {
			if errors.Is(err, app.ErrVerification) {
				os.Exit(shellintegration.UnverifiedHandoffExitCode)
			}
			os.Exit(shellintegration.HandoffExitCode)
		}
		if errors.Is(err, app.ErrVerification) {
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

func newRootCommand(ctx context.Context) *cobra.Command {
	return &cobra.Command{
		Use:   "clai [request...]",
		Short: "AI-powered terminal assistant",
		Long: `AI-powered terminal assistant. Run clai alone for an interactive session.

  clai --question <question>    Ask for an answer without running commands.
  clai --project <question>     Allow read-only project searches and share excerpts.
  clai --execute <request>      Propose one command under your risk policy.
  clai --agent <task>           Work through one task under your risk policy.
  clai --agent --check '<command>' <task>
                                Offer to verify the result once with Bash.
  clai copy                     Copy the latest recorded command.

CLAI can offer agent mode for a multi-step request in a terminal.
Set agent_appetite=1 to start it and share task results automatically.
Set agent_max_actions to limit each task (1 to 50, default 10).
Command risk and project access checks still apply. You can also use
clai agent <task> or type /agent <task> at the interactive prompt.

Use --skill NAME to select a local Agent Skill. Inspect context with
clai context show or clai skills --help without an API key.`,
		Version:            app.CurrentVersion(),
		DisableFlagParsing: true,
		SilenceErrors:      true,
		SilenceUsage:       true,
		Args:               cobra.ArbitraryArgs,
		RunE: func(command *cobra.Command, args []string) error {
			if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
				return command.Help()
			}
			if len(args) == 1 && (args[0] == "--version" || args[0] == "-v") {
				fmt.Fprintf(command.OutOrStdout(), "clai version %s\n", app.CurrentVersion())
				return nil
			}
			if len(args) >= 1 && args[0] == "shell-init" {
				if len(args) != 2 {
					return fmt.Errorf("usage: clai shell-init bash|zsh|pwsh|powershell")
				}
				initialization, err := app.ShellInit(args[1])
				if err != nil {
					return err
				}
				fmt.Fprintln(command.OutOrStdout(), initialization)
				return nil
			}
			if runner.InsideCLAI() {
				return errors.New(runner.NestedAgentError)
			}
			application, err := app.New(ctx, os.Stdin, os.Stdout, os.Stderr)
			if err != nil {
				return err
			}
			defer func() {
				if closeErr := application.Close(); closeErr != nil {
					fmt.Fprintln(os.Stderr, "WARNING:", closeErr)
				}
			}()
			return application.Run(ctx, args)
		},
	}
}
