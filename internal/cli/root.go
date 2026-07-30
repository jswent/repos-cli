// Package cli implements the repos command-line interface.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/spf13/cobra"
)

// version is overridden via ldflags by goreleaser
// (-X github.com/jswent/repos-cli/internal/cli.version=...).
var version = "dev"

// Version reports the release version, falling back to module build info for
// `go install ...@vX.Y.Z` builds where ldflags were not set.
func Version() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return version
}

// usageError marks errors caused by invalid invocation; Main exits 2 for them.
type usageError struct{ err error }

func (u *usageError) Error() string { return u.err.Error() }
func (u *usageError) Unwrap() error { return u.err }

// exactArgs is cobra.ExactArgs but classified as a usage error.
func exactArgs(n int) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) != n {
			return &usageError{fmt.Errorf("accepts %d arg(s), received %d", n, len(args))}
		}
		return nil
	}
}

// NewRootCmd builds the repos command tree.
func NewRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "repos",
		Short:         "Clone and manage git repositories under a standard directory layout",
		Version:       Version(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &usageError{err}
	})
	cmd.AddCommand(
		newAddCmd(),
		newListCmd(),
		newPathCmd(),
		newRmCmd(),
		newConfigCmd(),
	)
	return cmd
}

// Main runs the CLI and returns the process exit code.
func Main() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := NewRootCmd().ExecuteContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "repos: %v\n", err)
		var ue *usageError
		if errors.As(err, &ue) {
			return 2
		}
		return 1
	}
	return 0
}
