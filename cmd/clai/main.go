package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/merefield/clai/internal/app"
	"github.com/merefield/clai/internal/runner"
	"github.com/merefield/clai/internal/shellintegration"
	"github.com/merefield/clai/internal/ui"
	"github.com/merefield/clai/internal/update"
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
		ui.ReportError(os.Stderr, err)
		os.Exit(1)
	}
}

func newRootCommand(ctx context.Context) *cobra.Command {
	return &cobra.Command{
		Use:                "clai [request...]",
		Short:              "AI-powered terminal assistant",
		Version:            app.CurrentVersion(),
		DisableFlagParsing: true,
		SilenceErrors:      true,
		SilenceUsage:       true,
		Args:               cobra.ArbitraryArgs,
		RunE: func(command *cobra.Command, args []string) error {
			if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
				return help(ui.New(nil, command.OutOrStdout(), command.ErrOrStderr(), false))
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
			if isUpdateCommand(args) {
				return update.Run(ctx, args[1:], app.CurrentVersion(), command.OutOrStdout(), command.ErrOrStderr())
			}
			if len(args) > 0 && args[0] == "config" {
				console := ui.New(nil, command.OutOrStdout(), command.ErrOrStderr(), false)
				return app.ConfigCommand(console, nil, args[1:])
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

// Keep free-form requests like "clai update my packages" as prompts. Invalid
// updater flags must not fall through to a model request.
func isUpdateCommand(args []string) bool {
	return len(args) > 0 && args[0] == "update" && (len(args) == 1 || strings.HasPrefix(args[1], "-"))
}

func help(console *ui.Console) error {
	return console.Guide("CLAI · terminal assistant", "Run clai alone for an interactive session.",
		ui.Group{Title: "Ask and run", Rows: [][2]string{
			{"clai <request>", "Ask a question or describe a task."},
			{"clai --question <text>", "Answer without running commands."},
			{"clai --project <text>", "Allow read-only searches and share excerpts."},
			{"clai --execute <text>", "Propose one command under your risk policy."},
			{"clai --skill NAME <text>", "Use a local skill for this request."},
			{"clai copy", "Copy the latest recorded command."},
		}},
		ui.Group{Title: "Agent mode", Rows: [][2]string{
			{"clai --agent <task>", "Work through a task under your risk policy."},
			{"clai agent <task>", "Use /agent <task> inside a session."},
			{"clai --agent --check CMD", "Verify once with Bash. Put the task after CMD."},
		}},
		ui.Group{Title: "Local commands", Rows: [][2]string{
			{"clai config show", "Inspect approvals, access and result sharing."},
			{"clai config --help", "Explain approvals and the agent action limit."},
			{"clai setup", "Choose a main model, command approvals and an optional decision provider."},
			{"clai context show", "Inspect local guidance."},
			{"clai skills --help", "Find and use local skills."},
			{"clai update [--check]", "Install the latest release or just check for updates."},
			{"clai --version, -v", "Show the installed version."},
			{"clai --help, -h", "Show this guide."},
		}})
}
