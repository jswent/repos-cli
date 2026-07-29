package cli

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/jswent/repos-cli/internal/git"
	"github.com/jswent/repos-cli/internal/local"
)

func newListCmd() *cobra.Command {
	var verbose bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List cloned repositories",
		Args:  exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, _, err := loadConfig()
			if err != nil {
				return err
			}
			root, err := cfg.RootDir()
			if err != nil {
				return err
			}
			repos, err := local.List(root)
			if err != nil {
				return err
			}
			if !verbose {
				for _, r := range repos {
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s/%s\n", r.Owner, r.Name)
				}
				return nil
			}
			gc, err := git.New()
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			for _, r := range repos {
				origin, oerr := gc.OriginURL(r.Path)
				if oerr != nil {
					origin = "-"
				}
				_, _ = fmt.Fprintf(w, "%s/%s\t%s\n", r.Owner, r.Name, origin)
			}
			return w.Flush()
		},
	}
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show origin URLs")
	return cmd
}
