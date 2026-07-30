package cli

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/jswent/repos-cli/internal/config"
	"github.com/jswent/repos-cli/internal/tui"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "View and edit host resolution priority",
		Args:  exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !term.IsTerminal(int(os.Stdout.Fd())) || !term.IsTerminal(int(os.Stdin.Fd())) {
				return runConfigList(cmd)
			}
			return runConfigTUI(cmd)
		},
	}
	cmd.AddCommand(newConfigListCmd(), newConfigAddHostCmd(), newConfigRemoveHostCmd())
	return cmd
}

func newConfigListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "Print hosts in resolution order",
		Args:  exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runConfigList(cmd)
		},
	}
}

func runConfigList(cmd *cobra.Command) error {
	cfg, _, err := loadConfig()
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
	for i, h := range cfg.Hosts {
		_, _ = fmt.Fprintf(w, "%d.\t%s\t%s\t%s\n", i+1, h.Name, h.Host, h.Protocol)
	}
	return w.Flush()
}

func runConfigTUI(cmd *cobra.Command) error {
	cfg, path, err := loadConfig()
	if err != nil {
		return err
	}
	final, err := tea.NewProgram(tui.NewHostsModel(cfg.Hosts)).Run()
	if err != nil {
		return fmt.Errorf("running config editor: %w", err)
	}
	m, ok := final.(tui.HostsModel)
	if !ok || !m.Saved() {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "no changes saved")
		return nil
	}
	cfg.Hosts = m.Hosts()
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := cfg.Save(path); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), "saved")
	return nil
}

func newConfigAddHostCmd() *cobra.Command {
	var name, protocol string
	cmd := &cobra.Command{
		Use:   "add-host <hostname>",
		Short: "Add a git host (appended at lowest priority)",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConfigAddHost(cmd, args[0], name, protocol)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "alias for the host (default: first hostname label)")
	cmd.Flags().StringVar(&protocol, "protocol", "ssh", "clone protocol: ssh or https")
	return cmd
}

func runConfigAddHost(cmd *cobra.Command, hostname, name, protocol string) error {
	cfg, path, err := loadConfig()
	if err != nil {
		return err
	}
	if name == "" {
		label := strings.SplitN(hostname, ".", 2)[0]
		if !config.ValidAlias(label) {
			return fmt.Errorf("derived alias %q from hostname is not a valid alias (must match [a-z0-9_-]+); pass --name", label)
		}
		if _, taken := cfg.HostByAlias(label); taken {
			return fmt.Errorf("derived alias %q is already in use; pass --name", label)
		}
		name = label
	}
	cfg.Hosts = append(cfg.Hosts, config.Host{Name: name, Host: hostname, Protocol: protocol})
	if err := cfg.Validate(); err != nil {
		return &usageError{err}
	}
	if err := cfg.Save(path); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "added %s (%s) at priority %d\n", name, hostname, len(cfg.Hosts))
	return nil
}

func newConfigRemoveHostCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove-host <name|hostname>",
		Short: "Remove a configured host",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConfigRemoveHost(cmd, args[0])
		},
	}
}

func runConfigRemoveHost(cmd *cobra.Command, target string) error {
	cfg, path, err := loadConfig()
	if err != nil {
		return err
	}
	h, ok := cfg.HostFor(target)
	if !ok {
		return fmt.Errorf("no configured host matches %q", target)
	}
	// Aliases are unique (Validate enforces it), so the first Name match is
	// the host HostFor returned.
	for i := range cfg.Hosts {
		if cfg.Hosts[i].Name == h.Name {
			cfg.Hosts = append(cfg.Hosts[:i], cfg.Hosts[i+1:]...)
			break
		}
	}
	if err := cfg.Save(path); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "removed %s (%s)\n", h.Name, h.Host)
	return nil
}
