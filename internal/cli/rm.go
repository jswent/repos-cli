package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jswent/repos-cli/internal/git"
	"github.com/jswent/repos-cli/internal/local"
	"github.com/jswent/repos-cli/internal/zoxide"
)

func newRmCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "rm <owner/repo | repo>",
		Short: "Delete a local clone",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRm(cmd, args[0], force)
		},
	}
	cmd.Flags().BoolVarP(&force, "force", "f", false, "delete without confirmation")
	return cmd
}

func runRm(cmd *cobra.Command, arg string, force bool) error {
	cfg, _, err := loadConfig()
	if err != nil {
		return err
	}
	root, err := cfg.RootDir()
	if err != nil {
		return err
	}
	p, err := local.Path(root, arg)
	if err != nil {
		return err
	}
	gc, err := git.New()
	if err != nil {
		return err
	}

	if dirty, derr := gc.IsDirty(p); derr == nil && dirty {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s has uncommitted changes\n", p)
	}
	if unpushed, uerr := gc.HasUnpushed(p); uerr == nil && unpushed {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s has commits not on any remote\n", p)
	}

	if !force {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "delete %s? [y/N] ", p)
		line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
		default:
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "aborted")
			return nil
		}
	}

	if err := os.RemoveAll(p); err != nil {
		return fmt.Errorf("removing %s: %w", p, err)
	}
	// Clean up the owner directory if now empty (fails otherwise; ignore).
	_ = os.Remove(filepath.Dir(p))
	// Drop the now-dangling zoxide entry. This fails for a repo that was
	// never indexed, which is expected and ignored.
	if cfg.ZoxideEnabled() {
		_ = zoxide.Remove(cmd.Context(), p)
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "removed %s\n", p)
	return nil
}
