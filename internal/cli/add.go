package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/jswent/repos-cli/internal/config"
	"github.com/jswent/repos-cli/internal/git"
	"github.com/jswent/repos-cli/internal/giturl"
	"github.com/jswent/repos-cli/internal/local"
	"github.com/jswent/repos-cli/internal/resolve"
	"github.com/jswent/repos-cli/internal/zoxide"
)

// loadConfig loads (creating if absent) the config and returns it with its path.
func loadConfig() (*config.Config, string, error) {
	path, err := config.DefaultPath()
	if err != nil {
		return nil, "", err
	}
	cfg, err := config.Load(path)
	if err != nil {
		return nil, "", err
	}
	return cfg, path, nil
}

func newAddCmd() *cobra.Command {
	var hostFlag string
	cmd := &cobra.Command{
		Use:   "add <owner/repo | alias:owner/repo | url>",
		Short: "Clone a repository into the standard layout",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAdd(cmd, args[0], hostFlag)
		},
	}
	cmd.Flags().StringVar(&hostFlag, "host", "", "clone from this host (alias or hostname), skipping resolution")
	return cmd
}

func runAdd(cmd *cobra.Command, raw, hostFlag string) error {
	in, err := giturl.Parse(raw)
	if err != nil {
		return &usageError{err}
	}
	// Validate the invocation itself before touching the filesystem or the
	// network, so a malformed command fails even when the destination is
	// already cloned.
	if in.Kind == giturl.Direct && hostFlag != "" {
		return &usageError{errors.New("--host cannot be combined with a full URL")}
	}
	cfg, _, err := loadConfig()
	if err != nil {
		return err
	}
	// aliasHost is meaningful only for Kind == Alias; resolving it here keeps
	// unknown-alias and alias/--host conflicts ahead of the destination check.
	var aliasHost config.Host
	if in.Kind == giturl.Alias {
		aliasHost, err = hostForAlias(cfg, in.Alias, hostFlag)
		if err != nil {
			return err
		}
	}
	root, err := cfg.RootDir()
	if err != nil {
		return err
	}
	gc, err := git.New()
	if err != nil {
		return err
	}

	// giturl.Parse already rejects "."/".." and separators in owner and repo,
	// but the destination is about to be written to: verify containment here
	// too rather than trusting a single layer.
	dest := filepath.Join(root, in.Owner, in.Repo)
	if !local.Under(root, dest) {
		return fmt.Errorf("%s/%s: escapes repository root %s", in.Owner, in.Repo, root)
	}
	_, statErr := os.Stat(dest)
	switch {
	case statErr == nil:
		origin, oerr := gc.OriginURL(dest)
		if oerr != nil {
			origin = "unknown"
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "already cloned: %s (origin: %s)\n", dest, origin)
		// Re-adding a repo is still a statement of interest in it, so let it
		// bump the rank rather than making the shorthand a dead end.
		indexClone(cmd, cfg, dest)
		return nil
	case !errors.Is(statErr, os.ErrNotExist):
		return fmt.Errorf("checking %s: %w", dest, statErr)
	}

	cloneURL, err := cloneURLFor(cmd, cfg, gc, in, aliasHost, hostFlag)
	if err != nil {
		return err
	}

	if err := gc.Clone(cmd.Context(), cloneURL, dest, cmd.ErrOrStderr(), cmd.ErrOrStderr()); err != nil {
		return err
	}
	indexClone(cmd, cfg, dest)
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), dest)
	return nil
}

// indexClone records dest in the zoxide index, so a freshly cloned repo is
// reachable by `z <repo>` without having been visited first. Errors are
// dropped: the clone itself succeeded, and an unindexed path is not worth
// failing the command or nagging about.
func indexClone(cmd *cobra.Command, cfg *config.Config, dest string) {
	if cfg.ZoxideEnabled() {
		_ = zoxide.Add(cmd.Context(), dest)
	}
}

// hostForAlias resolves an alias prefix against the configured hosts and
// rejects a --host flag naming a different host. It depends only on the input
// and the config, so it is safe to call before any filesystem or network work.
func hostForAlias(cfg *config.Config, alias, hostFlag string) (config.Host, error) {
	h, ok := cfg.HostByAlias(alias)
	if !ok {
		return config.Host{}, fmt.Errorf("unknown host alias %q (%s)", alias, knownAliases(cfg))
	}
	if hostFlag != "" && hostFlag != h.Name && hostFlag != h.Host {
		return config.Host{}, &usageError{fmt.Errorf("alias prefix %q conflicts with --host %q", alias, hostFlag)}
	}
	return h, nil
}

// knownAliases renders the configured aliases for use in an error message.
func knownAliases(cfg *config.Config) string {
	names := cfg.AliasNames()
	if len(names) == 0 {
		return "none configured; add one with 'repos config add-host'"
	}
	return "known aliases: " + strings.Join(names, ", ")
}

// cloneURLFor determines the URL to clone from, resolving across configured
// hosts when the input is a bare owner/repo shorthand and no --host was given.
// Invocation validity is assumed to have been checked by the caller.
func cloneURLFor(cmd *cobra.Command, cfg *config.Config, gc *git.Client, in giturl.Input, aliasHost config.Host, hostFlag string) (string, error) {
	switch {
	case in.Kind == giturl.Direct:
		return in.CloneURL, nil

	case in.Kind == giturl.Alias:
		return giturl.URLFor(aliasHost.Protocol, aliasHost.Host, aliasHost.User(), in.Owner, in.Repo), nil

	case hostFlag != "":
		h, ok := cfg.HostFor(hostFlag)
		if !ok {
			// A hostname not present in config is allowed; assume SSH.
			h = config.Host{Name: hostFlag, Host: hostFlag, Protocol: "ssh"}
		}
		return giturl.URLFor(h.Protocol, h.Host, h.User(), in.Owner, in.Repo), nil

	default:
		h, url, err := resolve.Resolve(cmd.Context(), gc, cfg.Hosts, in.Owner, in.Repo,
			time.Duration(cfg.ProbeTimeoutSeconds)*time.Second)
		if err != nil {
			return "", err
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "found on %s\n", h.Host)
		return url, nil
	}
}
