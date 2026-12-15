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
	"github.com/merefield/clai/internal/shellintegration"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := newRootCommand(ctx).ExecuteContext(ctx); err != nil {
		if errors.Is(err, app.ErrShellHandoff) {
			os.Exit(shellintegration.HandoffExitCode)
		}
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

func newRootCommand(ctx context.Context) *cobra.Command {
	return &cobra.Command{
		Use:                "clai [request...]",
		Short:              "AI-powered terminal assistant",
		Long:               "AI-powered terminal assistant. Use clai --question <question> for an answer or clai --execute <request> for a command proposal governed by your risk policy. Use clai --project <question> to allow read-only project searches and share excerpts with your provider for one request. Use clai copy to copy the latest command. Use --skill NAME to select a local Agent Skill. Inspect context with clai context show or clai skills --help without an API key.",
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
