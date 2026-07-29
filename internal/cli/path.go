package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/jswent/repos-cli/internal/local"
)

func newPathCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "path <owner/repo | repo>",
		Short: "Print the local path of a cloned repository",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := loadConfig()
			if err != nil {
				return err
			}
			root, err := cfg.RootDir()
			if err != nil {
				return err
			}
			p, err := local.Path(root, args[0])
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), p)
			return nil
		},
	}
}
