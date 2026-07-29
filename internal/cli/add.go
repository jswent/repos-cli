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
	"github.com/jswent/repos-cli/internal/resolve"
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
	cfg, _, err := loadConfig()
	if err != nil {
		return err
	}
	root, err := cfg.RootDir()
	if err != nil {
		return err
	}
	gc, err := git.New()
	if err != nil {
		return err
	}

	dest := filepath.Join(root, in.Owner, in.Repo)
	if _, statErr := os.Stat(dest); statErr == nil {
		origin, oerr := gc.OriginURL(dest)
		if oerr != nil {
			origin = "unknown"
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "already cloned: %s (origin: %s)\n", dest, origin)
		return nil
	}

	cloneURL, err := cloneURLFor(cmd, cfg, gc, in, hostFlag)
	if err != nil {
		return err
	}

	if err := gc.Clone(cmd.Context(), cloneURL, dest, cmd.ErrOrStderr(), cmd.ErrOrStderr()); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), dest)
	return nil
}

// cloneURLFor determines the URL to clone from, resolving across configured
// hosts when the input is a bare owner/repo shorthand and no --host was given.
func cloneURLFor(cmd *cobra.Command, cfg *config.Config, gc *git.Client, in giturl.Input, hostFlag string) (string, error) {
	switch {
	case in.Kind == giturl.Direct:
		if hostFlag != "" {
			return "", &usageError{errors.New("--host cannot be combined with a full URL")}
		}
		return in.CloneURL, nil

	case in.Kind == giturl.Alias:
		h, ok := cfg.HostByAlias(in.Alias)
		if !ok {
			return "", fmt.Errorf("unknown host alias %q (known aliases: %s)",
				in.Alias, strings.Join(cfg.AliasNames(), ", "))
		}
		if hostFlag != "" && hostFlag != h.Name && hostFlag != h.Host {
			return "", &usageError{fmt.Errorf("alias prefix %q conflicts with --host %q", in.Alias, hostFlag)}
		}
		return giturl.URLFor(h.Protocol, h.Host, h.User(), in.Owner, in.Repo), nil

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
